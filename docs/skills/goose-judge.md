# The Goose judge (`scripts/judges/goose_judge.py`)

`goose_judge.py` is a `--judge-cmd` that asks a model through Goose. It is the
[CLI judge](cli-judge.md) with Goose as the transport: the same request shapes (single,
batch, `{"describe": true}`), the same prompt, verdict options and `out_of_scope` rule,
the same identity check and the same answer checks, imported from `cli_judge.py`, not
copied. This page says what differs. Steven's ruling of 2026-12-01 (ops u687) accepts
Goose as the judge harness and model, pinned and named in the Result
(asg-agent-team-ethan#705, evidencebook-skills#711).

## Use it, pinned

Name the provider, the model and the Goose version, and pass the matching judge id:

```console
$ scripts/report.sh --spec packs/eu-ai-act-obligations/compiled/compiled.json \
    --profile tau2 --date "$DAY" --out report.html --capsulectl capsulectl \
    --judge-backend live \
    --judge-cmd "python3 scripts/judges/goose_judge.py --provider claude-acp --model claude-sonnet-5-5 --goose-version 1.59.2" \
    --judge-model-id "goose:claude-acp:claude-sonnet-5-5"
```

All three of `--provider`, `--model` and `--goose-version` are required together. The judge
answers only under `goose:<provider>:<model>` and refuses any other `judge_model_id` before it
calls Goose. `--model current` is refused: Goose's ACP providers treat it as "keep the agent's
own model" and never send it, so the pin would not name the model that judged. `--goose PATH`
names the binary (default: `goose` on `PATH`, else the one inside Goose.app). `--timeout`
(default 500 seconds) stays below `run_daily.py`'s 600-second `--judge-timeout`.
`--judge-backend live` only stops `report.sh` and `run_case_set.py` from stamping the id as a
mock's.

Use `claude-acp`, the only provider a pinned judge accepts (below) and the one it was measured with: it runs on a Claude subscription
you already have, signed in through Claude Code, and the judge passes Goose no API key (below), so
a provider that needs one fails rather than billing it. Goose's own OAuth providers
(`chatgpt_codex`, `gemini_oauth`) keep their sign-in under Goose's config folder, which a pinned
call replaces with an empty one: they would ask to sign in again on every call, so they are not
supported here.

## How Goose is called

Every request is one `goose run --no-profile --no-session --max-turns 1 --output-format json
--system <the CLI judge's system prompt> --instructions -` with the prompt on stdin, in an empty
temporary working directory, under the timeout. Before the call `goose --version` must print
`--goose-version`.

The call is isolated from the person's Goose set-up:

- `GOOSE_PATH_ROOT` is a fresh temporary folder holding a config written for this call: the one
  provider, and every Goose extension switched off (Goose hands extensions to an ACP agent as MCP
  servers).
- `GOOSE_DISABLE_KEYRING=true`, so Goose never opens the keychain (and never raises its dialog).
- `GOOSE_MODE=approve`, so `claude-acp` starts Claude Code in its default permission mode. Goose's
  default, `auto`, would start it with `bypassPermissions`. `chat` starts it in plan mode, whose
  reminder to write a plan file led the model to answer a tau2-live case with a plan instead of the
  verdict (5 of 5 runs; 5 of 5 answered with `approve`).
- No tools. No `GOOSE_MODE` stops them on its own: with `chat`, `claude-acp` started Claude Code in plan
  mode, and Claude Code ran a tool its own permission rules allowed (plan mode allows reads) before
  Goose sees the call. Goose then prints "Tool call was denied." whatever ran. In a live check
  with Goose 1.59.2, Claude Code read a file outside its folder that way, and the session also
  offered the person's claude.ai connectors (mail, documents) and Claude Code's own session tools.
  So each call's working directory holds a `.claude/settings.json` whose one rule,
  `{"permissions": {"deny": ["*"]}}`, denies every tool, including any added later, and
  `ENABLE_CLAUDEAI_MCP_SERVERS=false` keeps the connectors out. Checked live after the fix: asked
  for its tools, the session answered `NONE`, and a Read never ran (Claude Code's transcript holds
  no tool result).
- A preflight. Before each judging call, a session set up the same way is asked which tools it
  has, and the judge refuses unless the answer is `NONE`, so the evidence is never sent to a
  session that says it has a tool. It is one small extra model call per request; `{"describe":
  true}` makes no model call.
- A check of the session itself. The preflight is the model's word, in another session. So after
  each call the judge reads Claude Code's own transcript of that session (under
  `~/.claude/projects/`, named after the call's working directory). It refuses the answer if the
  session asked for any tool or got any tool result, or if the transcript is not wholly readable
  (no file, a line it cannot parse, or no assistant turn), and it then deletes the transcript, which holds the evidence. This check is why a pinned judge accepts only `--provider claude-acp`.
- The environment is built, not inherited: `HOME`, `PATH`, `USER`, `LOGNAME`, `LANG` and `TMPDIR`
  (`KEPT_ENV`, so a subscription provider finds its own login and adapter), plus `GOOSE_PROVIDER`,
  `GOOSE_MODEL`, `GOOSE_MODE`, `GOOSE_DISABLE_KEYRING`, `GOOSE_PATH_ROOT` and
  `ENABLE_CLAUDEAI_MCP_SERVERS`. No API key and no other `GOOSE_*` setting reaches Goose.

After the call the answer's own `metadata.inference.provider` and `requestedModel` must equal
`--provider` and `--model`, or the answer is refused; there is no fallback provider. The reply
must be one JSON object (optionally in one ```` ```json ```` fence), then `cli_judge.py`'s checks
apply: every requested criterion answered once, none extra, each verdict one that criterion may
take, a rationale for each. Any failure is a refusal: non-zero exit, the reason on stderr, nothing
on stdout.

On a timeout or an interrupt the judge kills Goose's process group and every descendant it can
find in the process table, which reaches the ACP adapter Goose starts in its own process group.
A judge killed outright (SIGKILL) cannot clean up, so `--timeout` stays below the caller's.

Each answer carries `call`: Goose's session id, input and output tokens, the `cost_usd` Goose
reports, and the SHA-256 of the request sent. These are per-call evidence, not part of the pin.

## What the pin covers

`{"describe": true}` returns `instruction_template_digest`, `pinned_model`
(`goose:<provider>:<model>`), and `goose_version`, `goose_provider` and `goose_model`.
`scripts/judge_pin.py` folds all of them into the judge pin: the three Goose fields ride in
`sampling_params` beside the digest, so the pin input every judged report seals, and every judged
claim of the Result states as `x-judge-pin.pin` (case-set and day Results alike), names the Goose
version, provider and model and the instruction digest. `judge_pin.py` refuses a description with
only some of the three, an empty one, model `current`, or a model id that is not
`goose:<provider>:<model>` on both sides. A judge that describes none of them pins exactly as before.

The digest covers what `cli_judge.py` hashes for its own prompt (template, options, system prompt,
answer schema, the source of the prompt and state builders and of `scripts/airline_facts.py`) plus
how this judge starts Goose and reads it: the argv, the config it writes, the environment it builds
and the source of its answer and provider checks. It does not depend on the provider or model,
which the pin names on their own. The guards that only refuse (the version check, the preflight
and the transcript check) are not in it: they decide whether an answer is accepted, not what it
says.

## An unpinned run is an experiment

Without `--provider`, `--model` and `--goose-version` the judge runs on the person's own Goose
configuration, which Goose reads itself through a link from a throwaway `GOOSE_PATH_ROOT` to the
folder it would read anyway (`GOOSE_PATH_ROOT/config` when that is absolute, else
`$XDG_CONFIG_HOME/goose`, else `~/.config/goose`); keychain still closed and
`GOOSE_MODE=approve`, as for a pinned call.
Nothing is copied, and the sessions Goose 1.59 records for claude-acp even with `--no-session` land
under the throwaway root and are deleted with it. Goose may still write to the linked folder, as it
does whenever the person runs it. It answers only under
`goose:experiment (unpinned: ...)` (`EXPERIMENT_MODEL_ID`) and labels the output and every answer
`experiment`. Its `{"describe": true}` exits non-zero, so `run_daily.py`, `run_case_set.py` and
`rollup_day.py` cannot build a pin for it: nothing is sealed under it and no Result is built from
it. The tau2-live demo's default judge (`demo/tau2-live/goose_judge.py`, a thin entry onto this
one) is this experiment. The demo calls the judge directly and seals only its model id in the
signed verdict: given the three pin flags, the version, provider and model checks run on every
call, but the verdict records `goose:<provider>:<model>`, not the Goose version or the instruction
digest. A Result that names the whole pin comes from `rollup_day.py` (a day Result over the
reports `run_daily.py` sealed) or `run_case_set.py` (a case-set Result).

## Agreement on the EU AI Act rows

`packs/eu-ai-act-obligations/fixtures/cases.json` holds labelled cases for the pack's ten judged
rows, and `scripts/judge_agreement.py` measures a judge against them (resumable, one checkpoint
per case; see its docstring). The measured run and its numbers are in
[the pack README](../packs/eu-ai-act-obligations/README.md#judge-agreement).

## What the Goose judge does not promise

- **The model behind a name.** `requestedModel` is the model Goose asked for, not a build the
  provider served; the same name can be re-served.
- **A host with managed policy.** Claude Code reads the deny-all rule from the project settings in
  the call's working directory, and an organisation's managed policy can override project rules.
  Managed policy has many sources (`managed-settings.json`, its `managed-settings.d/` drop-ins, the
  device-management preference files), so the judge does not read them: it refuses to run on a host
  where any of them exists (`MANAGED_POLICY_PATHS`), and such a host is out of scope.
- **An account with server-managed policy.** Claude Code can also fetch an organisation's policy
  from the server through the signed-in account, with no local file. A judge account with
  server-managed Claude Code policy is out of scope. There, the preflight before every judging call
  (which runs on the same account, so under the same policy) and the transcript check refuse any
  tool use, the latter only after the call.
- **A check inside the judging session before the evidence is sent.** Goose offers none: the
  preflight runs in another session, and the transcript check comes after the call.
- **The agent's own context.** `claude-acp` runs Claude Code, which still loads the person's own
  instructions (for example `~/.claude/CLAUDE.md`, with what it says about them) into the judge's
  context; the judge cannot switch that off through Goose. It has no tools to act on them, and the
  prompt tells the model to use only the evidence.
- **Calibration beyond its cases.** The agreement figures cover the labelled cases only.
- **Rationale, evidence-only reading, cost and privacy**: as for the [CLI judge](cli-judge.md).
  `cost_usd` is Goose's estimate; on a subscription provider nothing is billed per call.
