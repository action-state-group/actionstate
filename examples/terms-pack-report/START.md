# A report over your own agent's log

In about five minutes: a page that shows whether what could be read of your own Claude Code session's tool-call log
reached a book with no gap declared, and a bundle behind it that `capsulectl verify --bundle` checks. No model is called
and no model API key is needed (the commands make their own signing keys). You need Python 3.10 or later:
`python3 --version` shows yours.

**You play both parts here.** A report like this is for two people: the one whose agent ran (the holder) and the one who
asks them about it (the auditor), who does not take the holder's word for the verdict. Trying it alone, you are both, so
the commands make two profiles, one for each.

**What the pack checks.** [`goose-record-keeping`](../../packs/goose-record-keeping/pack.json) version 0.2.0, despite its
name not specific to Goose, has three terms: the log was imported, no gap was declared, no row arrived late or was
refused. It checks what the import could see of the log on its way into the book, not what your agent did: a call that
was already gone from the log when it was read cannot be noticed. Packs about what an agent did are the
next step ([actionstate#3310, item 8](https://github.com/action-state-group/actionstate/issues/3310)).

## What you need

- macOS on Apple silicon, or Linux (amd64 or arm64), with `git`, `curl`, `jq`, `shasum`, `tar` and Python 3.10 or later
  with its `venv` module.
- A folder in which you have used [Claude Code](https://code.claude.com/docs/en/overview), recently enough that it still
  holds the session's log (30 days unless you changed it). For another host, see [Another host](#another-host).

## 1. Install

Open a terminal, go to the folder you used Claude Code in, and run this there. Then stay in that terminal for the whole
page.

```bash
PROJECT=$PWD
```

If you installed before, run it again: it brings the checkout up to date and skips what is already done.

```bash
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o "$f" && /bin/bash "$f"
```

It ends with `Set-up is done at ...`. Then (if you set `QUICKSTART_DIR`, enter the checkout under it instead):

```bash
cd ~/outcome-report/evidencebook-skills && . .venv/bin/activate
export PATH="$VIRTUAL_ENV/bin:$HOME/.local/bin:$PATH"
export T=$PWD/examples/terms-pack-report P=$PWD/packs/goose-record-keeping W=$PWD/compiler/wording
```

## 2. Read your log

The reader takes the session last written for the folder in `PROJECT`, with its subagents' logs, from where Claude Code
keeps them (`~/.claude/projects/`); it stops if that session used no tool. To take another session, name its file after
the script: `claude_code_reader.py SESSION.jsonl --out ...`.

```bash
if [ -n "${PROJECT:-}" ]; then
  RUN=$(date +%Y%m%d-%H%M%S) OUT=~/own-log-$RUN HOLDER=own-holder-$RUN AUDITOR=own-auditor-$RUN
  mkdir -p "$OUT/packs" && (cd "$PROJECT" && python3 "$T/claude_code_reader.py" --out "$OUT/rows.jsonl") && cd "$OUT"
else
  echo 'PROJECT is not set. Run this, then paste the block again: cd <your project folder> && PROJECT=$PWD'
fi
```

**Expect:** `N tool calls from .../<session>.jsonl -> .../rows.jsonl`. The file holds ids, times and tool names: no
prompt, reply, argument or output. Each run makes its own folder and its own two profiles, so you can run the page again.

## 3. Put it in the holder's book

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

**Expect:** `Digested N new host records and sealed 0 records of their own ...`. Every row read is committed to the book by
its digest. A reader can also mark a row as a spend request, a handoff, a payment page or an approval; a marked row, and
the rows within 30 minutes of one, are then sealed as records of their own as well. The reader in step 2 marks none, so
this run seals none. The last file is the holder's permission: the auditor may ask by this pack,
and is shown only the pack's five fields: each record's type, the three lists the terms read, and how many entries
an import pass committed for the first time.

If the reader could not read part of the log, the `Digested` line counts the gaps: the import is recorded all the same,
and the report will count that term as Not met. If no `Digested` line appears, stop here: the message above says
why. One import takes at most 12 MiB of rows, about 30,000 tool calls; for a longer session, name a smaller one.

The two `.seed` and two `.cseed` files are private keys: do not send them. To remove a run, delete its `~/own-log-...`
folder and its two profiles under `${XDG_CONFIG_HOME:-$HOME/.config}/capsule/profiles/`.

## 4. Ask, answer, and build the report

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

**Expect:** `{"outcome":"artifact","reason":null}`, `{"proven":true}`, `{"verdict":"VALID"}`, then
`{"verdict":"VALID","claims":3,"page":"written"}`. Open `report.html` in that folder: it counts the three terms as Met, Not met or Could
not decide, and names the pack and its version. Its banner reads **Incomplete**, **No outside witness has vouched for
this log**: expected here, since the bundle verifies but both books are yours and nobody outside them has seen them.

With release v0.47.0 the page then says its presentation failed and does not list the terms one by one
([actionstate#3785](https://github.com/action-state-group/actionstate/issues/3785)).

## What the report does not show

That the log is true or complete: it holds what Claude Code wrote down, and the reader declares only what it could not
read. That your agent did the right thing. That anyone but you vouches for it: no outside witness has seen these books,
and the page says so.

## Another host

The book imports `backfill-source-record/v0` lines from any host. Write them with your own reader of its log: the fields
are in [BACKFILL.md, "Input"](../../plugin/go/BACKFILL.md#input-backfill-source-recordv0). Instead of step 2, run
`RUN=$(date +%Y%m%d-%H%M%S) OUT=~/own-log-$RUN HOLDER=own-holder-$RUN AUDITOR=own-auditor-$RUN; mkdir -p "$OUT/packs" && cd "$OUT"`,
write your lines to `rows.jsonl` there, and go on at step 3.

The same flow between two parties, with a declared gap, is [the sample walk-through](README.md).
