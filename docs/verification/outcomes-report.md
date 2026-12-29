# An outcome report over recorded conversations (packs and judge)

**Promised by:** [examples/quickstart/RUNBOOK.md](https://github.com/action-state-group/actionstate/blob/main/examples/quickstart/RUNBOOK.md), <https://actionstate.ai/terms-packs>
**Needs:** path A of [install.md](install.md). The mock judge needs no account; a live judge (step 5) needs a signed-in Claude Code or Codex.

**Before you start.** Use a clean machine or account: no `capsulectl`, no checkout, no profiles. Write down the
platform (`uname -sm`), the time at each step, what you typed differently from this sheet, and every place you had
to guess, wait without a word or read a term nobody explained: each is a finding.

**Never** name a public witness in a command you type, pay real money, or reuse a key you care about.

## Commands

```bash
cd ~/outcome-report/evidencebook-skills && . .venv/bin/activate
export PATH="$VIRTUAL_ENV/bin:$HOME/.local/bin:$PATH"
judge_args=()
```

```bash
capsulectl book pack compile packs/airline-support-outcomes/pack-source.yaml \
  --out packs/airline-support-outcomes/compiled
git diff --exit-code --stat -- packs/airline-support-outcomes/compiled && echo "compiled files unchanged"
```

```bash
capsulectl key generate --output producer.seed > producer.json
capsulectl key generate --output checkpoint.seed > checkpoint.json
capsulectl profile create --name tau2 --type jsonl --jsonl-path ./store \
  --namespace tau2 --log-id tau2-airline --log book --operator tau2-demo \
  --signing-key-file producer.seed --trusted-key "$(jq -r .public_key producer.json)" \
  --checkpoint-signing-key-file checkpoint.seed --checkpoint-trusted-key "$(jq -r .public_key checkpoint.json)"
capsulectl book window init --profile tau2 --period none
capsulectl store init --profile tau2
```

```bash
python3 examples/quickstart/tau2_reader.py rows \
  --results examples/airline-data/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json \
  --no-handoff --out ./tau2 &&
capsulectl book backfill run --profile tau2 --case-books --source ./tau2/rows.jsonl > ./tau2/pass.json &&
python3 examples/quickstart/tau2_reader.py cases --plan ./tau2 --pass ./tau2/pass.json &&
jq -r '.conversations[] | "\(.task_id) \(.book_id)"' ./tau2/plan.json | while read -r task case; do
  capsulectl book case publish --profile tau2 --case "$case" --request "./tau2/requests/task-$task.json" > /dev/null
done &&
capsulectl book case list --profile tau2 | jq '.cases | length'
```

```bash
python3 judge/run_case_set.py --profile tau2 \
  --spec packs/airline-support-outcomes/compiled/compiled.json \
  --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
  --holder-checkpoint-key "$(jq -r .public_key checkpoint.json)" \
  --from 2025-06-05 --to 2025-06-05 --payloads selected --seal --out ./airline-report --jobs 8 "${judge_args[@]}"
```

```bash
capsulectl book report check --profile tau2 --page ./airline-report/report.html
cp ./airline-report/report.html edited.html && printf '\n<!-- edited -->' >> edited.html
capsulectl book report check --profile tau2 --page edited.html
```

## What you should see

`compiled files unchanged`; `50`; `"verification": "pass"`, `"verdict": "VALID"`; `report check` says `match`, and `mismatch` (exit 5) on an edited page.

## Where to stop

At the first `Expect` that differs.

## What to save

`airline-report/report.html`, the run summary.

## Results at v0.51.0 (2026-12-29)

Scripted runs (the commands fed to a shell) unless a line says typed by hand; a scripted run is not a hand run.

Linux arm64, release commit and current `main`: pass (step 8 about 30 s with the mock judge). amd64 (full-system emulated VM): steps 3, 6 and 7 passed; step 8 was stopped unfinished to free the machine. Live judge (step 5), the three-conversation route of `docs/skills/claude-code.md` on the clean macOS account with a signed-in Claude: all three packs VALID in about 3 minutes, `report check` match. The report pages are **not yet viewed**.
