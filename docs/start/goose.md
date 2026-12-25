# Start: Goose

A Goose plugin records each tool call in a signed log on your machine, and `capsulectl verify --bundle` checks the last
one. Arguments and results are recorded as digests. The plugin is capsule-evidence's; what it records and what it
cannot see are in
[its page](https://github.com/action-state-group/capsule-evidence/blob/main/docs/adapters/goose-hooks.md).

**With a provider that runs its own tools, such as `claude-acp`, this records nothing and nothing warns you.** Step 4
checks that something was recorded.

## What you need

macOS on Apple silicon or Linux, with [goose](https://goose-docs.ai/docs/getting-started/installation) 1.60.0 or later
set up with a provider, `git`, `curl`, `jq`, `shasum`, `tar` and Python 3.10 or later (with `venv`).

## 1. Install

```bash
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o "$f" && /bin/bash "$f"
```

## 2. A profile named `goose`

```bash
export PATH="$HOME/.local/bin:$PATH"
mkdir -p ~/.capsule && chmod 700 ~/.capsule && cd ~/.capsule
capsulectl key generate --output "$HOME/.capsule/goose.key" > goose.json
capsulectl key generate --output "$HOME/.capsule/goose-checkpoint.key" > goose-checkpoint.json
capsulectl profile create --name goose --type sqlite --sqlite-path "$HOME/.capsule/goose.db" \
  --namespace goose --log-id goose --operator me \
  --signing-key-file "$HOME/.capsule/goose.key" --trusted-key "$(jq -r .public_key goose.json)" \
  --checkpoint-signing-key-file "$HOME/.capsule/goose-checkpoint.key" \
  --checkpoint-trusted-key "$(jq -r .public_key goose-checkpoint.json)" > /dev/null
capsulectl store init --profile goose > /dev/null
```

The two `.key` files are private keys: do not send them. If the profile is already there, `profile create` says so:
skip this step.

## 3. The plugin, for one project

Put your project's folder in the first line.

```bash
cd ~/my-project
git clone -q --depth 1 https://github.com/action-state-group/capsule-evidence.git ~/.capsule/capsule-evidence
mkdir -p .agents/plugins
cp -R ~/.capsule/capsule-evidence/examples/goose-hooks-capsule/capsule-hooks .agents/plugins/
```

To stop recording later, follow
["Turn it off"](https://github.com/action-state-group/capsule-evidence/blob/main/docs/adapters/goose-hooks.md#turn-it-off).

## 4. Use goose

Start goose in that project, from the same terminal (so that it finds `capsulectl`), ask for something that runs a command, such as
"Run `ls` with your shell tool", then quit.

```bash
cd ~/my-project
goose
```

```bash
capsulectl cll list --profile goose | jq '.entries | length'
```

**Expect:** a number above 0. If it is 0, nothing is being recorded.

## 5. Checkpoint, bundle, verify

```bash
cd ~/.capsule
capsulectl cll checkpoint create --profile goose | jq .checkpoint
ID=$(capsulectl cll list --profile goose --limit 1000 | jq -r '.entries[-1].capsule_id')
capsulectl bundle --profile goose --root $ID --out goose-bundle.json > /dev/null
capsulectl verify --bundle goose-bundle.json | jq '{verdict, say}'
```

**Expect:** `"verdict": "VALID"`. The bundle holds the last record and the one it follows from. `say` names one
extension, `producer-key/v1`, that this command does not interpret. `VALID` means they are unchanged since they were
signed and are in the log at the checkpoint. It does not show that every call was recorded, and nobody outside your
machine has vouched for the log.
