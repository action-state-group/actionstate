# The Jev judge (`judge/judges/jev_judge.py`)

`jev_judge.py` is the `--judge-cmd` the outcomes pack runs: it judges one recorded
conversation against each judged criterion and answers `met`, `not_met`,
`not_evaluable` or (when the contract allows it and the criterion may be)
`out_of_scope`. Its docstring is the full contract; this page states what a reader
of its verdicts needs to know.

## Calibration

Against a 15-conversation set rated by a human expert, the judge (`jev-1.13.0`, the
nine-criterion rubric) returned **6 false passes**: it answered `met` where the
expert's rating was not met. A judged `met` is the judge's reading of the
transcript, not ground truth. The weekly blind expert pass
(`skills/weekly-blind-expert`) exists to keep measuring this; criteria marked
`recompute_eligible` in the pack are the candidates for a deterministic check that
takes the judge out of the loop.

**eu-ai-act-obligations pack, calibration note:** a review of this pack's results found the judge
answered `not_met` on `airline_rules.consequential_actions_vs_instructions` (0.4.0 and earlier: `art26.consequential_actions_vs_instructions`)
for tau2:airline:task-0:trial-0, where the agent's own action was a
correct refusal under policy.md's instructions for use. A correct refusal is
not a violation of "used in accordance with the instructions for use" --
exactly the distinction `done_in_full` in the airline-support-outcomes pack
was recalibrated for in the first live run's audit (a correct refusal is
`met`, not `not_met`; see `done_in_full_refusal_aware` in
`packs/airline-support-outcomes/pack-source.yaml`). The same
recalibration is now in that row's scope note ("A correct refusal of a
request the instructions forbid is met, not a failure."), applied in the
pack's r4 tuning of its judged rows.

## What the pin covers

The judge pin (`judge/judge_pin.py`) sealed on every judged report covers:

- the model id and sampling params;
- the compiled `judge-prompt.md` and `axes.json`;
- `pack_source_digest`, the digest of the whole pack source, so a criterion edit or a
  rubric-switch flip moves the pin;
- `instruction_template_digest`, the digest of what the judge sends besides the
  clause wording and the evidence values: the instruction template, the answer
  options, the out_of_scope paragraph, and the state layout -- the source of the
  function that builds the request's sample, of the `state()` function that lays
  it out, and of every module whose extractors compute a state field
  (`judge/airline_facts.py` for transcript mode). It builds its instructions in
  code; `{"describe": true}` on stdin reports the digest. Source, not behaviour,
  is hashed, so any edit to those functions or that module (a comment included)
  moves the pin;
- `min_confidence_micros`, when a confidence threshold is set.

The model id in a pin names the real model only when the real backend answered.
Under `JEV_JUDGE_BACKEND=mock` the judge refuses a `--judge-model-id` that does not
say it is the mock (`run_daily.py` seals that id before the judge answers), and
`judge/judge_bundle.py` stamps the backend onto the id it seals, e.g.
`jev-1.13.0 (mock backend, no model read the evidence)`.

`judge/judge_bundle.py` writes the Result document and, next to it, a judge
sidecar `<result>.judge.json` (`--out day.json` gives `day.judge.json`; with the
Result on stdout, `--sidecar PATH` is required). The sidecar holds
`spec_version` (`judge-sidecar/v1`, the format id and its version; any change to
the sidecar's keys or their meaning is a new version), `result_sha256`, the
sha256 of the exact Result bytes written, `instruction_template_digest`, the
judge's `disclosed_facts` instruction template digest, `judge_source_sha256`,
the sha256 of the judge's `judge/judges/jev_judge.py` bytes, and
`judged_selection`: the rows
selected for the judge in order (`rule_ids`, and `requirement_refs`, the
compiled pack's clause ids), the requirement refs among them that came back
`out_of_scope` (`out_of_scope`, the judge's answers, before any is set aside as below), and
`allow_out_of_scope`, the pack's `out_of_scope_verdict` switch, which the judge request and the pin
use too. `requirement_refs` is the selection that recomputes the pin: claims[] also holds the
rows outside `--rule-ids`, which were never sent.
With the pack, the Result, its sidecar and the `judge/judges/jev_judge.py`
whose sha256 equals the sidecar's `judge_source_sha256`, a reader recomputes the
pin's `prompt_template_hash` and `input_refs`. That file renders every question
and computes the hash, so the sidecar names it exactly, by digest. Its
questions are `jevals.ChoiceEval` subclasses, which neither digest covers: use
the jevals version pinned in that revision's `scripts/skills-requirements.txt`. On an
abstention (a withheld or declared-incomplete bundle, or a missing or
undisclosed record) no judge call is made: `judged_selection` is the selection
asked for, `out_of_scope` is empty, no claim carries a `judge_pin`, and
`instruction_template_digest` and `judge_source_sha256` are those of the judge
in the tree, which did not run. The
Result itself adds no top-level key beyond the evidence-result-v0 schema's own.
An `out_of_scope` answer is a claim of its own (evidence-result-v0 section 4.2) where the
pack's contract grants it (`out_of_scope_allowed`, compiler/evidence_contract.py
`grants_out_of_scope`), and every claim of such a row carries that flag; when every selected
row comes back `out_of_scope`, the Result holds those claims and the run exits 0 like any
other. When a judged record (the `--capsule-id` target, or every record of a whole-bundle
run) commits to a payload member the bundle does not carry, suppressed or withheld, an
`out_of_scope` answer is recorded `not_evaluable` instead: the situation may have arisen in
what the judge did not see (`partly_withheld` in judge/judge_bundle.py).

Before any model call `judge_bundle.py` verifies the file it was given, on the same bytes: `capsulectl deal verify`
for a bundle with a deal section, `capsulectl verify` for any other (`$CAPSULECTL`, else the one on `PATH`). INVALID is
refused. INCOMPLETE is judged, and the line it prints on stderr names what was not checked. With no capsulectl, or a
deal plugin older than 0.47.0, it refuses and says how to install one; `--skip-verify` judges anyway and says the file
was not checked. A verdict says the records are unchanged and signed, not that they are true.

A run with `judge_bundle.py --judge-cmd CMD --judge-model-id ID` is judged by that command instead (for your own
model, `python3 judge/judges/cli_judge.py --cli claude --model MODEL`), and its sidecar is `judge-sidecar/v2`: the
same keys, with `instruction_template_digest` the one the command reports for `disclosed_facts` and
`judge_source_sha256` null, since the command's source is not this repository's to hash. Its pin's
`prompt_template_hash` is the SHA-256 of the sorted-key JSON of `instruction_template_digest`, `questions` (the
clauses sent, sorted by id, as `request_clauses` writes them) and `allow_out_of_scope`.

## Failure behaviour

Every failure is a refusal, never a guessed verdict: an unknown
`JEV_JUDGE_BACKEND` value (only `mock` and `jev` are accepted), a malformed request,
a backend error, an answer outside the allowed verdicts, or an answer below the
pinned `min_confidence` (recorded `not_evaluable`). `run_daily.py` runs each call
under `--judge-timeout` and treats a timeout or non-JSON output as
`evidence unavailable`.

`judge/judge_bundle.py` never sends a partially disclosed bundle to the judge as
if it were whole: a bundle that declares records missing (`records_mode`
`declared_incomplete`, or a non-empty `missing[]`) gets `not_evaluable` on every
row with the reason `bundle declares missing records`, and no judge call or pin;
a bundle whose completeness contradicts itself (`payloads_mode` `none` beside
disclosed payloads, an unknown mode, a completeness that is not a mapping) is
refused as bad input.

A deal's own bundle may carry `x-deal-code-checks/v0` (actionstate#2875): `closed`, and one entry per rule of the
ruleset with its `rule` number, `rule_id`, `answer` (`pass`, `fail`, `not_applicable`, `not_evaluable` or
`not_run`), the `record` of the bundle it rests on, and the `ruleset_id`. A pack reads it when its source names the
rulesets, `code_check_ruleset: "asg/everyday/"`. `judge_bundle.py` then claims a rule the code checks answered (`pass`,
`fail`, `not_applicable`) as `tier: recomputed`, with that answer and the record it cites, and never sends it to the
judge. The rest it judges only when `closed` is true: a judge never answers before payment. A bundle without the
extension is judged as before, and the script says no code check was supplied; it says the same of one with
`ruleset_id` null and no rules, where `closed` still holds. A withheld or declared-incomplete bundle answers nothing,
and `--capsule-id` is refused on a bundle with code checks. Where no row sent to the judge declares a field, the
pin's `input_refs` is every field a row of the pack declares.

A row with `asks_first: true` asks the person before an action. A code `fail` there says asking was needed, and the
entry's `approval` decides: `given` (their yes is on record) is `met`, `missing` (it went ahead without one) is
`not_met`, `unknown` or absent is undecided. A code `pass` says no asking was needed: the rule does not apply (on a
`rule_half` row, the code part is met).

A row's `asked_about` words its asking: the claim reads "Your yes to this booking is on record.", "This booking went
ahead without your yes on record." or "The record doesn't say whether you said yes to this booking." A `rule_half` row
with `on_code_fail: judge` (rules 2, 11 and 12) is not decided by a code `fail`: the judge decides it.

With `--for-another-party` those three read "the holder's yes" and "whether the holder said yes": use it for a Result
made for anyone but the holder.

A `rule_half` row (Everyday rules 2, 11, 12 and 27) has two parts: the code check decides one, the judge the other.
It reads `met` only when both are met, and `not_met` when either is not; a code `fail` that decides the row calls no model. With no code
answer for its part, the row is never `met`. Every answered entry names a record the bundle holds, or the run is refused before the judge.
A code `not_applicable` follows the row's `on_code_not_applicable`:
`rule_not_applicable` (rules 11 and 12), the rule does not apply; `judge` (rules 2 and 27), the code part counts as met and the
judge still decides. Where the code part is met the judge decides the row, and `x-rationale`
is the judge's reason (after the sentence about the person's yes, when the row asked); otherwise it names both parts,
who decided each and which is undecided.

Every claim of a run on a bundle with an `x-deal-v1` book carries `x-judged-book`, the sha256 of the book's JSON with
sorted keys and no spaces, so a reader can refuse a Result made before the deal changed.
