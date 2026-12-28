# Provenance-mode builder

`provenance_builder.py` maps an arbitrary source export (JSONL or CSV) into
`capsule-seal-request/v1` files that carry a `provenance_mode: backfilled` block
(`examples/backfill/test_provenance_builder.py` has its tests); `strip_labels.py`
removes hand labels from a record before it is sealed. Both are
operator-side data-prep scripts, not a compiler input.

Both readers (`provenance_builder.py` and `examples/quickstart/tau2_reader.py`) keep the source's own time
as given in the record's `occurred_at`: a date with no time stays a date (the RFC 3339 fields below read it as
midnight UTC), a time with no zone stays one, and the record's page shows it as
"timezone not stated" (a stated zone written in a spelling the page does not read, such as a space for `T`, is
respelled with the same clock time and offset). `source_asserted_at` and the times in the rows must be RFC 3339, which needs a zone, so
they read a time with no zone as UTC; so does the record's `timestamp` from `provenance_builder.py` (a tau2 case
request's `timestamp` is the import time).

tau2 runs do not come through here. They enter the way an agent host's own logs
do, each conversation into a case book of its own: `examples/quickstart/tau2_reader.py rows`
writes the `backfill-source-record/v0` rows, `capsulectl book backfill run --case-books`
imports them in one pass (each case book's import record declares its window and
gaps), `tau2_reader.py cases --pass` writes one seal request per conversation with
its `provenance_mode`, and `capsulectl book case publish` seals each into its book. See
[the outcome report runbook](../quickstart/RUNBOOK.md) (step 7) for the steps, and `judge/tests/tau2_book.sh` for the
sequence the pipelines run.

The seal request's `case` block, with `--case-model`:

- the `case` block gains `agent_model`;
- the case id becomes `tau2:<domain>:<agent_model>:task-<id>:trial-<n>`
  (default `tau2:<domain>:task-<id>:trial-<n>`);
- the ActionID, which is also the case book's id, becomes `urn:tau2:<domain>:<agent_model>:task-<id>:trial-<n>`.

The model must match `[A-Za-z0-9._-]+`: no `:` (the case id's separator) and no
`/` (the case id names files). A model such as `...-v1:0` or `openai/gpt-4.1` is
refused by `tau2_reader.py rows` before anything is written, because a book is
append-only and every reader would refuse the record later. **Use one mode per
shelf:** a shelf that mixes cases with and without `--case-model` holds two case
books for the same task and trial, and nothing merges them.

The bound `payload` carries `case`, `provenance` (results file, agent LLM,
user-simulator LLM, simulation id, seed, termination reason) and
`agent_interaction` (the real transcript, each tool call with its `requestor`
attribution). The gold outcome (`evaluation_criteria`, `reward_info`) is
deliberately excluded: the judge reads the desired outcome independently from the
dataset by `payload.case.task_id`.
