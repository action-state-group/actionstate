# A report over your own agent's log

In about five minutes: a page that shows, from your own Claude Code session, whether the agent's tool-call log reached
a book without a gap, and a bundle behind it that `capsulectl verify --bundle` checks. No model is called and no key is
needed.

**You play both parts here.** A report like this is for two people: the one whose agent ran (the holder) and the one who
asks them about it (the auditor), who does not take the holder's word for the verdict. Trying it alone, you are both, so
the commands make two profiles, `own-holder` and `own-auditor`.

**What the pack checks.** [`goose-record-keeping`](../../packs/goose-record-keeping/pack.json) version 0.1.0, despite its
name not specific to Goose, has three terms: the log was imported, no gap was declared, no row arrived late or was
refused. It checks that the log reached the book whole, not what your agent did. Packs about what an agent did are the
next step ([actionstate#3310, item 8](https://github.com/action-state-group/actionstate/issues/3310)).

## What you need

- macOS on Apple silicon, or Linux (amd64 or arm64), with `git`, `curl`, `jq`, `shasum`, `tar` and Python 3.10 or later
  with its `venv` module.
- A folder in which you have used [Claude Code](https://code.claude.com/docs/en/overview), recently enough that it still
  holds the session's log (30 days unless you changed it). For another host, see [Another host](#another-host).

## 1. Install

```bash
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o "$f" && /bin/bash "$f"
```

It ends with `Set-up is done at ...`. Then:

```bash
cd ~/outcome-report/evidencebook-skills && . .venv/bin/activate
export PATH="$VIRTUAL_ENV/bin:$HOME/.local/bin:$PATH"
export T=$PWD/examples/terms-pack-report P=$PWD/packs/goose-record-keeping W=$PWD/compiler/wording
```

## 2. Read your log

Put your folder in the first line, in place of `~/my-project`.

```bash
PROJECT=~/my-project
mkdir -p ~/own-log/packs && (cd "$PROJECT" && python3 "$T/claude_code_reader.py" --out ~/own-log/rows.jsonl) && cd ~/own-log
```

**Expect:** `N tool calls from .../<session>.jsonl -> .../rows.jsonl`. The file holds ids, times and tool names: no
prompt, reply, argument or output.

## 3. Put it in the holder's book

```bash
for n in holder auditor; do
  capsulectl key generate --output $PWD/$n.seed > $n.json
  capsulectl key generate --output $PWD/$n.cseed > $n.cjson
  capsulectl profile create --name own-$n --type jsonl --jsonl-path $PWD/$n-store \
    --namespace agent --log-id own-$n-log --log book --operator $n \
    --signing-key-file $PWD/$n.seed --trusted-key "$(jq -r .public_key $n.json)" \
    --checkpoint-signing-key-file $PWD/$n.cseed \
    --checkpoint-trusted-key "$(jq -r .public_key $n.cjson)" > /dev/null
  capsulectl store init --profile own-$n > /dev/null
done
capsulectl book backfill run --profile own-holder --source rows.jsonl | jq -r .summary
capsulectl book cll checkpoint create --profile own-holder | jq -c '{checkpoint, log_id}'
mkdir -p holder-store/book/derivations
jq -n --slurpfile p "$P/pack.json" '{document: $p[0], recipients: ["own-auditor"], forms: ["full_history"], fields: $p[0].fields}' \
  > holder-store/book/derivations/goose-record-keeping.json
```

**Expect:** `Digested N new host records ...`. The last file is the holder's permission: the auditor may ask by this pack,
and is shown only the pack's four fields.

The two `.seed` and two `.cseed` files are private keys: do not send them. To run this page again, remove `~/own-log` and
the two `own-*` files in `~/.config/capsule/profiles/`.

## 4. Ask, answer, and build the report

```bash
D=$(jq -cS . "$P/pack.json" | tr -d '\n' | shasum -a 256 | cut -d' ' -f1); echo "pack digest $D"
echo "{\"subject\":{\"full_history\":null},\"coverage\":{\"min_freshness\":1},\"derivation\":\"$D\"}" > ask.json
Q=$(capsulectl book request --profile own-auditor --request ask.json --responder own-holder --output ask.sent | jq -r .record_id)
capsulectl book respond --profile own-holder --request ask.sent --requester own-auditor --output answer.json | jq -c '{outcome, reason}'
A=$(capsulectl book request --profile own-auditor --for $Q --response answer.json \
  --responder-key "$(jq -r .public_key holder.json)" \
  --responder-checkpoint-key "$(jq -r .public_key holder.cjson)" | jq -r .record_id)
capsulectl book result derived-inputs --profile own-auditor --response $A > inputs.json
python3 "$T/evaluator.py" --pack "$P/pack.json" --inputs inputs.json > result.json
capsulectl book report derive --profile own-auditor --response $A --pack $D --result result.json --out bundle.json | jq -c '{proven}'
capsulectl verify --bundle bundle.json | jq -c '{verdict}'
capsulectl book report build --bundle bundle.json --card obligation \
  --wording "$W/goose-record-keeping-own-log-en.json" \
  --wording-digest "$(cat "$W/goose-record-keeping-own-log-en.sha256")" \
  --out report.html | jq -c '{verdict, claims, page}'
```

**Expect:** `{"outcome":"artifact","reason":null}`, `{"proven":true}`, `{"verdict":"VALID"}`, then
`{"verdict":"VALID","claims":3,"page":"written"}`. Open `~/own-log/report.html`: each of the three terms reads Met,
Missed or Could not decide, and the page names the pack and its version.

## What the report does not show

That the log is true or complete: it holds what Claude Code wrote down, and the reader declares only what it could not
read. That your agent did the right thing. That anyone but you vouches for it: no outside witness has seen these books,
and the page says so.

## Another host

The book imports `backfill-source-record/v0` lines from any host. Write them with your own reader of its log: the fields
are in [BACKFILL.md, "Input"](../../plugin/go/BACKFILL.md#input-backfill-source-recordv0). Then start at step 3.

The same flow between two parties, with a declared gap, is [the sample walk-through](README.md).
