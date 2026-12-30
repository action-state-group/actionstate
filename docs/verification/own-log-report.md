# A report over your own agent's log

**Promised by:** [examples/terms-pack-report/START.md](https://github.com/action-state-group/actionstate/blob/main/examples/terms-pack-report/START.md), <https://actionstate.ai/terms-packs>
**Needs:** path A of [install.md](install.md) and a folder in which Claude Code has been used (the log is read; no model is called).

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

Go to the folder in which you used Claude Code first (put yours in place of `~/my-project`):

```bash
cd ~/my-project && PROJECT=$PWD
```

```bash
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o "$f" && /bin/bash "$f"
```

```bash
cd ~/outcome-report/evidencebook-skills && . .venv/bin/activate
export PATH="$VIRTUAL_ENV/bin:$HOME/.local/bin:$PATH"
export T=$PWD/examples/terms-pack-report P=$PWD/packs/goose-record-keeping W=$PWD/compiler/wording
```

```bash
if [ -n "${PROJECT:-}" ]; then
  RUN=$(date +%Y%m%d-%H%M%S) OUT=~/own-log-$RUN HOLDER=own-holder-$RUN AUDITOR=own-auditor-$RUN
  mkdir -p "$OUT/packs" && (cd "$PROJECT" && python3 "$T/claude_code_reader.py" --out "$OUT/rows.jsonl") && cd "$OUT"
else
  echo 'PROJECT is not set. Run this, then paste the block again: cd <your project folder> && PROJECT=$PWD'
fi
```

```bash
for n in holder auditor; do
  capsulectl key generate --output "$OUT/$n.seed" > $n.json
  capsulectl key generate --output "$OUT/$n.cseed" > $n.cjson
  capsulectl profile create --name own-$n-$RUN --type jsonl --jsonl-path "$OUT/$n-store" \
    --namespace agent --log-id own-$n-log --log book --operator $n \
    --signing-key-file "$OUT/$n.seed" --trusted-key "$(jq -r .public_key $n.json)" \
    --checkpoint-signing-key-file "$OUT/$n.cseed" \
    --checkpoint-trusted-key "$(jq -r .public_key $n.cjson)" > /dev/null
  capsulectl store init --profile own-$n-$RUN > /dev/null
done
capsulectl book backfill run --profile $HOLDER --source rows.jsonl | jq -r .summary
capsulectl book cll checkpoint create --profile $HOLDER | jq -c '{checkpoint, log_id}'
mkdir -p holder-store/book/derivations
jq -n --slurpfile p "$P/pack.json" --arg a "$AUDITOR" '{document: $p[0], recipients: [$a], forms: ["full_history"], fields: $p[0].fields}' \
  > holder-store/book/derivations/goose-record-keeping.json
```

```bash
D=$(jq -cS . "$P/pack.json" | tr -d '\n' | shasum -a 256 | cut -d' ' -f1); echo "pack digest $D"
echo "{\"subject\":{\"full_history\":null},\"coverage\":{\"min_freshness\":1},\"derivation\":\"$D\"}" > ask.json
Q=$(capsulectl book request --profile $AUDITOR --request ask.json --responder $HOLDER --output ask.sent | jq -r .record_id)
capsulectl book respond --profile $HOLDER --request ask.sent --requester $AUDITOR --output answer.json | jq -c '{outcome, reason}'
A=$(capsulectl book request --profile $AUDITOR --for $Q --response answer.json \
  --responder-key "$(jq -r .public_key holder.json)" \
  --responder-checkpoint-key "$(jq -r .public_key holder.cjson)" | jq -r .record_id)
capsulectl book result derived-inputs --profile $AUDITOR --response $A > inputs.json
python3 "$T/evaluator.py" --pack "$P/pack.json" --inputs inputs.json > result.json
capsulectl book report derive --profile $AUDITOR --response $A --pack $D --result result.json --out bundle.json | jq -c '{proven}'
capsulectl verify --bundle bundle.json | jq -c '{verdict}'
capsulectl book report build --bundle bundle.json --card obligation \
  --wording "$W/goose-record-keeping-own-log-en.json" \
  --wording-digest "$(cat "$W/goose-record-keeping-own-log-en.sha256")" \
  --out report.html | jq -c '{verdict, claims, page}'
```

## What you should see

`N tool calls from ...`, `Digested ...`, `{"verdict":"VALID","claims":3,"page":"written"}`; the page's banner reads "Passed, with limits", and inside "Checks passed" with "No outside witness has vouched for this log".

## Where to stop

After `report.html` is written; open it (screen).

## What to save

`report.html`, `rows.jsonl`, the outputs.

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

Clean macOS account after a one-call Claude Code session: pass (VALID, 3 claims). Every run also printed, twice, `Readers older than capsulectl v0.1.27 or actionstate v0.47.0 will call this file invalid`.

Run by hand by a tester (macOS on Apple silicon, v0.51.0 release, 2026-12-29), over a 4-tool-call Claude Code session: **pass, with findings**. Every expected line appeared and the page read "Passed, with limits" and "Checks passed" (headless Chrome at 1280 and 390 px, light and dark, offline; not a window on the desktop). Typed differently: the source was pinned with `QUICKSTART_REF`, the Python packages came from a local cache, and `CLAUDE_CONFIG_DIR` was set for the reader. Findings: [#4186](https://github.com/action-state-group/actionstate/issues/4186), [#4187](https://github.com/action-state-group/actionstate/issues/4187), [#4140](https://github.com/action-state-group/actionstate/issues/4140), [#4143](https://github.com/action-state-group/actionstate/issues/4143), [#4069](https://github.com/action-state-group/actionstate/issues/4069).
