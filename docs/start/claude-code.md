# Start: Claude Code

A Claude Code hook records each tool call of a session in a signed log on your machine, and `capsulectl verify
--bundle` checks the last one. Arguments and results are recorded as digests; the records stay on your machine. This
records what happens from now on, not sessions that already ran.

## What you need

macOS on Apple silicon or Linux, with [Claude Code](https://code.claude.com/docs/en/overview) signed in, `git`, `curl`,
`jq`, `shasum`, `tar` and Python 3.10 or later (with `venv`).

## 1. Install

```bash
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o "$f" && /bin/bash "$f"
```

## 2. A log and its keys

```bash
export PATH="$HOME/.local/bin:$PATH"
RUN=$(date +%Y%m%d-%H%M%S) && export DIR=$HOME/capsule-claude-code-$RUN PROFILE=claude-code-$RUN
mkdir -m 700 "$DIR" && cd "$DIR"
capsulectl key generate --output "$DIR/record.seed" > record.json
capsulectl key generate --output "$DIR/checkpoint.seed" > checkpoint.json
capsulectl profile create --name $PROFILE --type sqlite --sqlite-path "$DIR/log.db" \
  --namespace agent --log-id claude-code --operator me \
  --signing-key-file "$DIR/record.seed" --trusted-key "$(jq -r .public_key record.json)" \
  --checkpoint-signing-key-file "$DIR/checkpoint.seed" \
  --checkpoint-trusted-key "$(jq -r .public_key checkpoint.json)" > /dev/null
capsulectl store init --profile $PROFILE > /dev/null
```

The two `.seed` files are private keys: do not send them.

## 3. The hook

`capsulectl hook` is told what Claude Code's hook messages mean by `host.json`; `settings.json` runs it around every
tool call.

```bash
cat > host.json <<'END'
{
  "spec_version": "capsule-hook-host/v0",
  "host": "claude-code",
  "fields": {"event": "hook_event_name", "session": "session_id", "call_id": "tool_use_id", "tool": "tool_name",
             "input": "tool_input", "output": "tool_response", "error": "error"},
  "events": {"PreToolUse": {"phase": "before"}, "PostToolUse": {"phase": "succeeded"},
             "PostToolUseFailure": {"phase": "failed"}, "SessionEnd": {"phase": "session_end"}},
  "read_only_tools": ["Read", "Glob", "Grep"],
  "shell_tools": {"Bash": "command"}
}
END
CMD="capsulectl hook --profile $PROFILE --host-file '$DIR/host.json' --record-reads || exit 1"
jq -n --arg c "$CMD" '[{matcher: "*", hooks: [{type: "command", command: $c, timeout: 10}]}] as $h
  | {hooks: {PreToolUse: $h, PostToolUse: $h, PostToolUseFailure: $h, SessionEnd: [{hooks: $h[0].hooks}]}}' > settings.json
```

## 4. Use Claude Code

In a project of yours, start a session with these settings added, and ask for something that uses a tool, such as
"Read README.md and tell me its first line". Then quit.

```bash
cd "$HOME/my-project" &&
claude --settings "$DIR/settings.json"
```

Only sessions started with `--settings` are recorded. `--record-reads` records plain reads too, so this first try has
something to show; drop it to record only calls that may change something. If a hook fails, the tool call still goes
ahead, so look at the log rather than assume.

## 5. Checkpoint, bundle, verify

```bash
cd "$DIR"
capsulectl cll checkpoint create --profile $PROFILE | jq .checkpoint
ID=$(a=0; while page=$(capsulectl cll list --profile $PROFILE --limit 1000 --after $a) && [ "$(printf %s "$page" | jq '.entries|length')" -gt 0 ]
  do printf %s "$page" | jq -r '.entries[-1].capsule_id'; a=$(printf %s "$page" | jq .next_after); done | tail -1)
B=bundle-$(date +%H%M%S).json
capsulectl bundle --profile $PROFILE --root "$ID" --out $B > /dev/null && capsulectl verify --bundle $B | jq '{verdict, say}'
```

**Expect:** `"verdict": "VALID"`. The bundle holds the last record and what it follows from: for a call that ran, its plan
and its outcome; a call that was refused may leave only the plan. `say` names one extension, `producer-key/v1`, that this command does not interpret. `VALID` means they are
unchanged since they were signed and are in the log at the checkpoint. It does not show that every call was recorded,
and nobody outside your machine has vouched for the log.
