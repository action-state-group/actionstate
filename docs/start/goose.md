# Start: Goose

A Goose plugin records the tool calls goose sends to its hooks in a signed log on your machine, and `capsulectl verify --bundle` checks the last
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

## 2. A log and its keys

```bash
export PATH="$HOME/.local/bin:$PATH"
RUN=$(date +%Y%m%d-%H%M%S) && export DIR=$HOME/capsule-goose-$RUN PROFILE=goose-$RUN
mkdir -m 700 "$DIR" && cd "$DIR"
capsulectl key generate --output "$DIR/record.key" > record.json
capsulectl key generate --output "$DIR/checkpoint.key" > checkpoint.json
capsulectl profile create --name $PROFILE --type sqlite --sqlite-path "$DIR/log.db" \
  --namespace goose --log-id goose --operator me \
  --signing-key-file "$DIR/record.key" --trusted-key "$(jq -r .public_key record.json)" \
  --checkpoint-signing-key-file "$DIR/checkpoint.key" \
  --checkpoint-trusted-key "$(jq -r .public_key checkpoint.json)" > /dev/null
capsulectl store init --profile $PROFILE > /dev/null
```

The two `.key` files are private keys: do not send them.

## 3. The plugin, for one project

Put your project's folder in the first line. The plugin is copied into that project, set to this run's profile.

```bash
PROJECT="$HOME/my-project"
git -c advice.detachedHead=false clone -q --depth 1 --branch capsulectl/v0.1.29 \
  https://github.com/action-state-group/capsule-evidence.git "$DIR/capsule-evidence"
if [ -e "$PROJECT/.agents/plugins/capsule-hooks" ]; then
  echo "this project already has capsule-hooks: remove it, or edit its profile name, before going on"
else
  mkdir -p "$PROJECT/.agents/plugins" &&
  cp -R "$DIR/capsule-evidence/examples/goose-hooks-capsule/capsule-hooks" "$PROJECT/.agents/plugins/" &&
  sed -i.bak "s/ goose || exit 1/ $PROFILE || exit 1/" "$PROJECT/.agents/plugins/capsule-hooks/hooks/hooks.json" &&
  rm "$PROJECT/.agents/plugins/capsule-hooks/hooks/hooks.json.bak"
fi
grep -c "$PROFILE" "$PROJECT/.agents/plugins/capsule-hooks/hooks/hooks.json"
```

git may print `warning: refs/tags/capsulectl/v0.1.29 … is not a commit!` for this clone: the tag is an annotated one, and
the folder it writes is that version.

**Expect:** `5`. goose runs one copy of a plugin folder name: if `~/.agents/plugins/capsule-hooks` is there already, move it
away first, or this project's copy may not be the one that runs. A second copy under another name records every call
twice.

To stop recording later, follow
["Turn it off"](https://github.com/action-state-group/capsule-evidence/blob/main/docs/adapters/goose-hooks.md#turn-it-off).

## 4. Use goose

Start goose in that project, from the same terminal (so that it finds `capsulectl`), ask for something that runs a command, such as
"Run `ls` with your shell tool", then quit. A goose with no saved configuration runs its own set-up first and then
quits: run `goose` again.

```bash
cd "$PROJECT" &&
goose
```

```bash
capsulectl cll list --profile $PROFILE | jq '.entries | length'
```

**Expect:** a number above 0. If it is 0, nothing is being recorded.

## 5. Checkpoint, bundle, verify

```bash
cd "$DIR"
capsulectl cll checkpoint create --profile $PROFILE | jq .checkpoint
ID=$(a=0; while page=$(capsulectl cll list --profile $PROFILE --limit 1000 --after $a) && [ "$(printf %s "$page" | jq '.entries|length')" -gt 0 ]
  do printf %s "$page" | jq -r '.entries[-1].capsule_id'; a=$(printf %s "$page" | jq .next_after); done | tail -1)
B=goose-bundle-$(date +%H%M%S).json
capsulectl bundle --profile $PROFILE --root "$ID" --out $B > /dev/null && capsulectl verify --bundle $B | jq '{verdict, say}'
```

**Expect:** `"verdict": "VALID"`. The bundle holds the last record and what it follows from. goose's `tree` and `analyze` calls are not recorded, and a
denied call may leave only a plan. `say` names one
extension, `producer-key/v1`, that this command does not interpret. `VALID` means they are unchanged since they were
signed and are in the log at the checkpoint. It does not show that every call was recorded, and nobody outside your
machine has vouched for the log.
