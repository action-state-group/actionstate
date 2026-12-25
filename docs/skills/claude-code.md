# Run a terms pack with Claude Code

For someone who has Claude Code and no Goose: judge a few sample airline support conversations with a
terms pack, on your own Claude login, and read the result. It takes the steps of the
[outcome report quickstart](../../examples/quickstart/RUNBOOK.md) on three conversations instead of fifty.
No Jev (hosted judge model) account or API key is needed.

Status: every step run by hand with a live Claude judge, on the three packs (the rerun after a mock run with the
FCA pack).

Three packs run this way: the airline support outcomes pack, the EU AI Act obligations pack and the
[UK FCA Handbook pack](../../packs/uk-fca-handbook-obligations/README.md), an example over selected provisions.

## What you need

- macOS on Apple silicon, or Linux (amd64 or arm64).
- Claude Code, installed and signed in (`claude auth status`).
- `git`, `curl`, `jq`, `shasum`, `tar` and Python 3.10 or later with its `venv` module.
- Optional: `gh` 2.68 or later, no sign-in needed. With it, the install also checks who published the release.
- About nine Claude calls on your plan: one per conversation for each pack.

## Set up, once

```bash
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/evidencebook/main/examples/quickstart/setup.sh -o "$f" && /bin/bash "$f"
```

It clones this repository into `~/outcome-report/evidencebook-skills`, installs `capsulectl` and its
plugins, and makes a Python environment. It ends with `Set-up is done at ...`. Then, in this terminal and in
any new one:

```bash
cd ~/outcome-report/evidencebook-skills && . .venv/bin/activate
export PATH="$VIRTUAL_ENV/bin:$HOME/.local/bin:$PATH"
```

## Set up a book and add the sample conversations

Run these once. They create a profile named `tau2` and write `producer.json`, `checkpoint.json` and `store/`
beside it. Running them again can truncate both JSON files and stop the report commands below from working, so to
run this page again from the top, start with a new `HOME` and set up again from the first step. In a new `HOME`,
sign in to Claude Code again first.

```bash
capsulectl key generate --output producer.seed > producer.json
capsulectl key generate --output checkpoint.seed > checkpoint.json
capsulectl profile create --name tau2 --type jsonl --jsonl-path ./store \
  --namespace tau2 --log-id tau2-airline --log book --operator tau2-demo \
  --signing-key-file producer.seed --trusted-key "$(jq -r .public_key producer.json)" \
  --checkpoint-signing-key-file checkpoint.seed --checkpoint-trusted-key "$(jq -r .public_key checkpoint.json)"
capsulectl book window init --profile tau2 --period none
capsulectl store init --profile tau2
python3 examples/quickstart/tau2_reader.py rows \
  --results examples/airline-data/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json \
  --tasks 0,1,4 --no-handoff --out ./tau2 &&
capsulectl book backfill run --profile tau2 --case-books --source ./tau2/rows.jsonl > ./tau2/pass.json &&
python3 examples/quickstart/tau2_reader.py cases --plan ./tau2 --pass ./tau2/pass.json &&
jq -r '.conversations[] | "\(.task_id) \(.book_id)"' ./tau2/plan.json | while read -r task case; do
  capsulectl book case publish --profile tau2 --case "$case" --request "./tau2/requests/task-$task.json" > /dev/null
done &&
capsulectl book case list --profile tau2 | jq '.cases | length'
```

The last line prints `3`.

## Judge with your Claude login

```bash
judge_args=(--judge-backend live --judge-cmd "python3 judge/judges/cli_judge.py --cli claude --model claude-sonnet-5-5" --judge-model-id claude-cli:claude-sonnet-5-5)
```

Set this in each new terminal before the commands below. Without it they use a mock judge, whose verdicts are
placeholders and judge nothing. To use Jev instead, see
[step 5 of the quickstart](../../examples/quickstart/RUNBOOK.md#5-choose-a-judge-real-runs-only).

The airline support outcomes pack:

```bash
python3 judge/run_case_set.py --profile tau2 \
  --spec packs/airline-support-outcomes/compiled/compiled.json \
  --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
  --holder-checkpoint-key "$(jq -r .public_key checkpoint.json)" \
  --from 2025-06-05 --to 2025-06-05 --payloads selected --seal --out ./airline-report "${judge_args[@]}"
```

The EU AI Act obligations pack:

```bash
python3 judge/run_case_set.py --profile tau2 \
  --spec packs/eu-ai-act-obligations/compiled/compiled.json \
  --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
  --holder-checkpoint-key "$(jq -r .public_key checkpoint.json)" \
  --from 2025-06-05 --to 2025-06-05 --seal --out ./eu-report "${judge_args[@]}"
```

The UK FCA Handbook pack:

```bash
python3 judge/run_case_set.py --profile tau2 \
  --spec packs/uk-fca-handbook-obligations/compiled/compiled.json \
  --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
  --holder-checkpoint-key "$(jq -r .public_key checkpoint.json)" \
  --from 2025-06-05 --to 2025-06-05 --seal --out ./fca-report "${judge_args[@]}"
```

The conversations were recorded on 5 June 2025, which is why `--from` and `--to` name that day.

Each command ends by printing a block of JSON, about a hundred lines. It worked when `report_build` in it shows
`"verification": "pass"` and `"verdict": "VALID"`.

## Read the result

Open `airline-report/report.html`, `eu-report/report.html` and `fca-report/report.html` in a browser. Each page works offline.

- The top of the page counts the conversations that met every rule that applied to them, and the rule checks
  as **Met**, **Not met**, **Could not decide** or **Out of scope (did not arise)**. The EU and FCA pages have a fifth
  count, **Could not be checked**: a rule that is worked out from data a sample transcript does not carry, so
  no judge was asked. **Could not decide** means the judge was asked and could not tell. A verdict is one
  reading of one rule in one conversation, not a finding that any agent complies, or does not comply, with a
  law.
- The EU page counts only rules already in force at the top, and lists the rest as not yet in force. Further
  down, **judge not stated** counts the results that code worked out, with no judge model; it is expected.
- All three pages start with **Incomplete** because no outside witness has vouched for this local book. That is
  expected here.
- Open the **Judged by** row to see the judge's model, `claude-cli:claude-sonnet-5-5`. If the page says
  **Verdicts are from a mock judge and are placeholders.**, the judge block above was not set: set it and run
  the three commands again, changing `--out ./airline-report` to `--out ./airline-live`, `--out ./eu-report`
  to `--out ./eu-live` and `--out ./fca-report` to `--out ./fca-live`, and open the reports in those folders
  instead. The old pages
  still check out, but they hold the mock's verdicts.

To check that a page is the one your book issued (use the `-live` path if you ran again):

```bash
capsulectl book report check --profile tau2 --page ./airline-report/report.html
capsulectl book report check --profile tau2 --page ./eu-report/report.html
capsulectl book report check --profile tau2 --page ./fca-report/report.html
```

Each prints `"page":"match"` and `"bundle_verification":"VALID"` (releases up to 0.45.0 name the second field `verification`).

The [EU AI Act pack's README](../../packs/eu-ai-act-obligations/README.md) lists what a conversation
transcript can and cannot show, which is why many of its rows are not decided or out of scope.

The FCA pack is an example over selected Handbook provisions, not a finding about any firm. These are airline
conversations, so many of its rows are out of scope, and its record rows cannot be checked from a transcript.
