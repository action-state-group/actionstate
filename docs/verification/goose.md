# Record a Goose session

**Promised by:** [docs/start/goose.md](https://github.com/action-state-group/actionstate/blob/main/docs/start/goose.md)
**Needs:** path A of [install.md](install.md), Goose 1.60.0 or later with a provider that lets goose run the tools (a provider that runs its own, such as `claude-acp`, records nothing) (standing tester).

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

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

Expect `5`. Then start goose, ask `Run \`ls\` with your shell tool`, and quit goose. A goose with no saved
configuration runs its own set-up first and then quits: run `goose` again.

```bash
cd "$PROJECT" &&
goose
```

```bash
capsulectl cll list --profile $PROFILE | jq '.entries | length'
```

```bash
cd "$DIR"
capsulectl cll checkpoint create --profile $PROFILE | jq .checkpoint
ID=$(a=0; while page=$(capsulectl cll list --profile $PROFILE --limit 1000 --after $a) && [ "$(printf %s "$page" | jq '.entries|length')" -gt 0 ]
  do printf %s "$page" | jq -r '.entries[-1].capsule_id'; a=$(printf %s "$page" | jq .next_after); done | tail -1)
B=goose-bundle-$(date +%H%M%S).json
capsulectl bundle --profile $PROFILE --root "$ID" --out $B > /dev/null && capsulectl verify --bundle $B | jq '{verdict, say}'
```

## What you should see

A number above 0 from `cll list`, then `"verdict": "VALID"`.

## Where to stop

At 0 records.

## What to save

The bundle, the outputs.

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

Run by hand by a tester (Apple silicon, a new home folder; actionstate v0.51.0 and capsulectl v0.1.29, goose 1.64.0
with a local Ollama model, 2026-12-29, this sheet at `685b24dec1`): **pass**, 2 records and `VALID`
([#4081](https://github.com/action-state-group/actionstate/issues/4081)). The sheet then cloned the plugin at
`capsulectl/v0.1.26`; it now names v0.1.29, the installed version, and that clone line has not been run by hand.
