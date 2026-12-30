# Record a Claude Code session

**Promised by:** [docs/start/claude-code.md](https://github.com/action-state-group/actionstate/blob/main/docs/start/claude-code.md)
**Needs:** path A of [install.md](install.md) and a signed-in Claude Code.

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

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

In a project of yours, ask for one tool use, then quit:

```bash
cd "$HOME/my-project" &&
claude --settings "$DIR/settings.json"
```
```bash
cd "$DIR"
capsulectl cll checkpoint create --profile $PROFILE | jq .checkpoint
ID=$(a=0; while page=$(capsulectl cll list --profile $PROFILE --limit 1000 --after $a) && [ "$(printf %s "$page" | jq '.entries|length')" -gt 0 ]
  do printf %s "$page" | jq -r '.entries[-1].capsule_id'; a=$(printf %s "$page" | jq .next_after); done | tail -1)
B=bundle-$(date +%H%M%S).json
capsulectl bundle --profile $PROFILE --root "$ID" --out $B > /dev/null && capsulectl verify --bundle $B | jq '{verdict, say}'
```

## What you should see

`"verdict": "VALID"`; `say` names `producer-key/v1` as not interpreted.

## Where to stop

After the verdict.

## What to save

The bundle, the outputs.

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

Clean macOS account, Claude Code 2.1.358: the Claude session was typed by hand in a tmux window over ssh, the other steps scripted: **pass** (VALID). Install needed the Python workaround of [install.md](install.md).
