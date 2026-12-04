# The CLI judge (`scripts/judges/cli_judge.py`)

`cli_judge.py` is a `--judge-cmd` for the outcomes pack that judges on the model
account a person already has: their own Claude Code (`claude -p`) or Codex
(`codex exec`) login, with no Jev account and no API key. It speaks the contract
`scripts/judges/jev_judge.py`'s docstring states and `scripts/run_daily.py` calls: a
single-clause request, a batch request (one call per conversation) and
`{"describe": true}`, and answers `met`, `not_met`, `not_evaluable` or, when the
contract allows it and the criterion may be, `out_of_scope`. It also judges the
`disclosed_facts` rows of `scripts/judge_bundle.py`. The Jev judge page is
[`jev-judge.md`](jev-judge.md); this page says what differs. The Goose judge
([`goose-judge.md`](goose-judge.md)) reuses this judge's prompt and answer checks.

## Use it

Name the CLI and the model in the command, and pass the matching judge id:

```console
$ scripts/report.sh --spec packs/airline-support-outcomes/compiled/compiled.json \
    --profile tau2 --date "$DAY" --out report.html --capsulectl capsulectl \
    --judge-backend live \
    --judge-cmd "python3 scripts/judges/cli_judge.py --cli claude --model claude-sonnet-5-5" \
    --judge-model-id "claude-cli:claude-sonnet-5-5"
```

For Codex: `--cli codex --model <codex model>` and `--judge-model-id codex-cli:<codex model>`.
`--judge-backend live` only stops `report.sh` from stamping the id as a mock; the command brings
its own credentials, the CLI's login. The judge refuses any `judge_model_id` that is not exactly
`<cli>-cli:<model>`, before it calls a CLI, so a sealed pin never names a model that did not read
the evidence. Pass a full model name: an alias such as `sonnet` is sealed as written and moves when
the CLI's alias does. `--timeout SECONDS` (default 500) bounds each CLI call and stays below
`run_daily.py`'s 600-second `--judge-timeout`, so this judge's own cleanup runs before `run_daily.py`
gives up. The CLI must be installed and signed in (`claude auth status`, `codex login status`).

## How each CLI is called

Every request is one non-interactive call: the prompt goes to the CLI's stdin, which is then
closed, and the CLI runs in an empty temporary directory, in its own process group, under the
timeout. On a timeout or an interrupt the whole group is killed, so no CLI child outlives a call.

- Claude Code: `claude -p --model M --tools "" --strict-mcp-config --setting-sources "" --disable-slash-commands --no-session-persistence --system-prompt ... --output-format json --json-schema ...`
- Codex: `codex exec --ephemeral --skip-git-repo-check --ignore-user-config --ignore-rules --disable shell_tool --disable apps --disable plugins --disable hooks -c web_search="disabled" --sandbox read-only -m M --output-schema FILE -o FILE -`

The child's environment drops `ANTHROPIC_API_KEY`, `ANTHROPIC_AUTH_TOKEN`, `OPENAI_API_KEY`,
`CODEX_API_KEY` and the provider and base-URL overrides (the list is `DROPPED_ENV`), so a call
runs on the CLI's login or fails instead of quietly billing a key. The answer must match a JSON
schema (`{"answers": [{id, verdict, rationale}]}`); the judge then checks every requested id is
answered once, none extra, and each verdict is one that clause may take (`out_of_scope` only when
the request allows it and the clause is not `never_out_of_scope`). Any failure is a refusal:
non-zero exit, the reason on stderr, nothing on stdout. `run_daily.py` then reports evidence
unavailable.

`min_confidence` is refused: a CLI returns no probabilities, so a request that carries a
threshold cannot be honored. The packs in this repository set none today.

## What the pin covers

`{"describe": true}` returns `instruction_template_digest` and `pinned_model`
(`<cli>-cli:<model>`). The digest, which `scripts/judge_pin.py` folds into the judge pin, is the
SHA-256 of what the judge sends and how it starts the CLI, besides the clause wording and the
evidence values: the prompt template of the request's mode, the answer options, the system prompt,
the answer schema, the source of the functions that build the prompt and its state, the source of
`scripts/airline_facts.py` (transcript mode), the argv of both CLIs and the dropped variable names.
Source, not behaviour, is hashed: any edit to those, a comment included, moves the pin, and the
test `test_the_digest_moves_with_every_piece_of_what_is_sent` fails if a piece stops counting.
The digest does not depend on `--cli` or `--model`; those ride in the id the pin seals.
What the pin cannot cover: the model behind a name. The same `claude-sonnet-5-5` or Codex model id
can be re-served, and neither CLI reports a model build, so a CLI judge's `met` is the judge's
reading of that day's model, as for any hosted model.

## What a CLI judge does not promise

- **Calibration.** The Jev judge's 6 false passes in 15 expert-rated conversations
  ([`jev-judge.md`](jev-judge.md)) say nothing about this judge; nobody has measured it against
  the expert set. Treat a `met` as the model's reading, not ground truth.
- **Rationale.** The rationale is the model's own text, written under the instruction to cite
  the turns and tool results it relied on; it is not checked against them.
- **Evidence-only reading.** Each CLI is switched into its smallest mode (no tools, or Codex's
  read-only sandbox with its shell, apps, plugins, hooks and web search off, an empty working
  directory, no user instructions). A model can still use what it knows; the prompt tells it to use
  only the evidence, and the judged conversation is framed as untrusted data, which lowers but
  does not remove prompt-injection risk (the same open risk `jev_judge.py` documents).
- **Cost and privacy.** Conversations go to the CLI's provider under the person's own account
  and plan, with that provider's retention terms. Batch mode makes one call per conversation.
