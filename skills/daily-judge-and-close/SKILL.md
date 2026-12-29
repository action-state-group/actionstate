---
name: daily-judge-and-close
description: Cron-run, once per day. Judge the day's cases against a compiled contract's clauses and seal the day's Close. No human in this loop; a failed seal stops the run and reports evidence unavailable.
---
# Daily judge-and-close

> **Pack-author skill.** For whoever writes and runs a Terms Pack (an Evidence Contract), not for an agent
> buying, selling or adjudicating; the agent skills teach only five verbs (check, record, ask, verify, show).
> This skill keeps its authoring commands.

Compiled per pack by `capsulectl book pack compile` from the `pack-source.yaml` that `outcome-pack-author` drafts; this file is the template the
compiler specialises, not something a customer edits by hand. Runs unattended, nightly.
There is no approval point in this loop by design — every judgment is pinned and every
seal either succeeds or the run stops and says so; nothing here waits on a human.

Runnable with `capsulectl` built from `capsule-evidence` main and its `capsulectl-book` plugin, over a book
profile whose case shelf holds one case book per support ticket (`book backfill run --case-books`, with `--place-at-stated-time` for a dated backfill, then
`book case publish --case` for each conversation, with `--backfilled` for a backfill so the conversation is committed at the ticket's stated day like the rest of its book). [`../../judge/run_daily.py`](../../judge/run_daily.py)
performs the steps below for one day, except `book reconcile`; `judge/tests/fresh_env.sh` and `judge/tests/fresh_env_outcomes.sh` run it
end to end on case books, and `judge/tests/test_cron_day_rule.py` shows the day rule below with a ticket imported
long after its day. Still pending: a `fold run` verb in the `capsulectl-engine` plugin (today it has only `check`). Until then, a `tier: recomputed`
clause runs through the deterministic checker `run_daily.py` registers for its id (`RECOMPUTE_CHECKS`), and a
judged clause may name a `recompute_precheck` that runs before the judge, which is asked only what the check
cannot decide. The airline pack's `within_fare_rules` does the latter: its check runs in `capsule-engine`
(`capsule-engine outcomes check`, built from `engine/go`; `$CAPSULE_ENGINE`, else on `PATH`). The run stops if a
check cannot run, or a recomputed clause has no registered checker.

**The day rule.** A case belongs to the UTC day of its first source row, whenever it was imported. Its
first source row is the earliest of the rows imported into its book, by the time the source system gives
it (for a support ticket, its conversation's first message); `book case set seal --from/--to` selects by
the same day. The run for day D judges the cases of D, and each report says `period: day:D`. The cron
never judges a ticket imported after its day's run: run `run_daily.py --date <its day>` (or `report.sh`
over the range) to judge it. The day comes from the source's own stated time, as imported: it is
self-attested, not witnessed. A Close covers what its book committed in its period, by commit time.

**Read the JSON.** Run `export CAPSULECTL_JSON=1` before the first command. It
matters when your tool runs a command in a terminal: a `capsulectl` that prints
plain lines there prints its JSON object instead, and an older one ignores the
variable. Output that is piped or captured is the same with or without it. A
command that prints text unless given `--json` still needs `--json`.

## Verbs this skill may call, and nothing else

- `book case list` — whether the profile has a case shelf at all: an empty shelf is a day with no
  cases, and an error stops the run (never read as an empty shelf).
- `book case set seal --cases all --payloads none` then `get --capsule-id` — read the shelf: one
  `case_bundle` per case book (record headers only, the conversation withheld by digest), and each
  record's payload by its own id. The whole shelf is read once, before anything is judged, and the
  day's cases are the books whose first source row is on the day. A shelf that one case set cannot
  hold (capsulectl's limits: 64 MiB of case bundles in all, and no case bundle over 8 MiB less
  128 KiB) is refused here, before anything is judged, and stays refused until the shelf is
  changed: the run says so. There is no supported way to change it yet (#846). A book of the day with no
  conversation Capsule yet (an import still running) is named in the run's log and not judged.
  The seal writes a new `case_bundle` only for a book that changed since its last one; the run
  seals the same selection once more at its end, so a re-run finds every bundle current. Re-running
  a day seals nothing new: a clause already judged under this pin, pack and conversation is not
  judged again, whichever script judged it (`run_case_set.py` too), and `book close` returns each
  book's existing Close (`already_closed: true`). Readers keep the lexicographically first capsule
  id per slot (`rollup_day`, and the weekly frame).
- `get` / `verify --capsule FILE` — resolve and authenticate each case before acting on
  it (`get --raw --output FILE`, then `verify`). Never act on an unverified record.
- No capsulectl verb, for now — for every clause this contract marked `tier: recomputed`, run
  the deterministic checker `run_daily.py` registers for its id (`RECOMPUTE_CHECKS`); a clause
  with none stops the run. No model runs for these clauses; the checker's verdict is final.
  When the `capsulectl-engine` plugin has `fold run`, `plugin ls` then `capsulectl-engine fold run
  --clause ID --profile NAME` takes this step's place.
- `judge pin FILE` — resolve the pinned judge (model id, prompt digest, axes digest,
  sampling) before judging anything. A day's judgments all cite the same pin; a pin that
  changed mid-day is a compile-time error, not something this skill silently absorbs.
- the pinned judge itself, over each case citing acts and method by digest — for every
  clause this contract marked `tier: judged`. The judge proposes a verdict (`met`/`not_met`/
  `not_evaluable`); this skill never overrides it and never infers a verdict for a case
  the judge could not reach. A deployment points the run at its pinned judge; tests use a
  deterministic stand-in that says it is one.
- `book case publish --case CASE --request FILE` — seal one `clause-report/v1` per case per judged
  clause into the case's own book (epistemic type `semantic_judgment`), citing the source case
  capsule and the judge pin.
- `book close --case CASE --period day --date DAY --counterparty BOOK_ID [--peer FILE --peer-checkpoint-key HEX]`
  — seal the day's Closes, one per case book: every book of the day, and every book that
  committed an import record, its conversation Capsule or a clause report on the day. Each
  covers what its book committed that day, so a ticket imported late by an ordinary import is
  in the Close for its import day, not for its own day (whose Close for that book then holds
  no record). A dated backfill is different (`book backfill run --case-books --place-at-stated-time`, then
  `book case publish --backfilled`): it commits the ticket's records at the ticket's stated
  day, each record saying so itself (`placement`: a self-attested time, plus the time the book
  really committed it), so the Close for that day covers them, and the Close states how many of
  its window's records are placed (`placed_records`). The run log reports it per Close
  (`window_records`, `window_backfilled`) and in total, read from `book close`'s output (a repeat reads the sealed Close), and a
  reader says a window with `window_backfilled > 0` holds records imported for that day, never
  records observed on it. `capsulectl` requires a counterparty: the one the contract
  names. With no peer bundle held, the Close is unilateral (every correlated exchange in
  it reads `INSUFFICIENT`) and the run log says so; it is not a lesser Close, it is an
  honest one for a single-party contract. A contract with no counterparty passes the
  compiled placeholder (`capsulectl book close` requires the flag today) and never invents a
  party. `book close` refuses a day that has not ended, so the run refuses such a day before
  reading or judging anything, and a cron runs the previous day: the reports a run seals are
  committed on the day it runs, so the judgments of day D's cases, made on D+1, are covered by
  the Close for D+1, sealed by the next run. `book close` also refuses a
  book whose times are displaced by a clock jump, and a day whose exchanges were pinned
  into the next; report the refusal verbatim as `evidence unavailable` for the Close and
  never work around it.
- `book reconcile --period day --counterparty BOOK_ID --peer FILE --peer-checkpoint-key HEX` (run by hand) —
  when the contract names a counterparty book, resolve the six states (MATCHED, A_ONLY,
  B_ONLY, CONFLICTING, INSUFFICIENT, UNRESOLVED) from the counterparty's held bundle.
  **Never a live query against the counterparty** — reconcile reads only what each side
  has already sealed and held. A day with an INSUFFICIENT count is reported as exactly
  that, never rounded up to MATCHED or silently dropped from the day's tally.

## Every action seals a record

Each report and the Close are the records of the judging and closing they did. Any
other action, such as `judge pin` run on its own or a roll-up, seals one capsule.
Seal it with `judge/skill_action.py`. That is one `skill-action/v1` capsule with
digests only (inputs, stdout, argv), never contents, paths, profile or environment.
For example:

```sh
python3 judge/skill_action.py --profile NAME --skill daily-judge-and-close --action judge-pin \
    --at 2026-09-23T23:59:59Z --input pin_input=PIN.json -- capsulectl judge pin PIN.json
```

`--at` fixes the capsule's timestamp, so a re-run with the same `--at` seals nothing
new. A failed action is sealed too (`outcome: failed`). If its record cannot be sealed,
the action reports `evidence unavailable` and the skill stops there. See
`docs/skills/skill-action-capsules.md`.

## Evidence policy

Every consequential action here (a fold result committed, a judgment sealed, a Close
sealed) must produce a record. If a seal fails at any step, this skill reports
`evidence unavailable` for that step, stops before the next consequential action for
the same case or clause, and does not infer that the underlying action — the fold
result, the judgment, the day itself — failed to occur just because its record could
not be made. A partial day (some clauses sealed, one seal failed) is reported as
exactly that: which clauses closed, which did not, and why.

## What this skill never does

Invent a fold for a `recomputed` clause that names no registered fold — that is a
compile-time rejection in `capsulectl book pack compile` (`outcome-pack-author`), not something this skill papers
over at run time. Judge a `recomputed` clause, or fold-check a `judged` one — the tier
is fixed at compile time. Reconcile against a live counterparty query. Re-open or
re-judge a case a prior day already sealed a report for. Decide the disclosure policy —
it reads `payloads`/`suppress` from its compiled resolved-spec and passes it through to
whatever later builds a bundle; it never chooses what to withhold.
