# Provenance-mode builder

`provenance_builder.py` maps an arbitrary source export (JSONL or CSV) into
`capsule-seal-request/v1` files that carry a `provenance_mode: backfilled` block
(`demo/backfill/test_provenance_builder.py` has its tests); `strip_labels.py`
removes hand labels from a record before it is sealed. Both are
operator-side data-prep scripts, not a compiler input.

tau2 runs do not come through here. They enter the way an agent host's own logs
do: `demo/quickstart/tau2_reader.py rows` writes the `backfill-source-record/v0`
rows, `capsulectl book backfill run` imports them in one pass (the import record
declares the pass's window and gaps), and `tau2_reader.py cases` writes one seal
request per conversation with its `provenance_mode`. See
[docs/quickstart.md](../../docs/quickstart.md) and
[demo/DEMO.md](../DEMO.md) (B2) for the steps, and `tests/tau2_book.sh` for the
sequence the pipelines run.

The seal request's `case` block, with `--case-model`:

- the `case` block gains `agent_model`;
- the case id becomes `tau2:<domain>:<agent_model>:task-<id>:trial-<n>`
  (default `tau2:<domain>:task-<id>:trial-<n>`);
- the ActionID becomes `urn:tau2:<domain>:<agent_model>:task-<id>:trial-<n>`.

The model must match `[A-Za-z0-9._-]+`: no `:` (the case id's separator) and no
`/` (the case id names files). A model such as `...-v1:0` or `openai/gpt-4.1` is
refused by `tau2_reader.py rows` before anything is written, because the book is
append-only and every reader would refuse the record later. **Use one mode per
book:** a book that mixes cases with and without `--case-model` holds two case-id
shapes for the same task and trial, and nothing merges them.

The bound `payload` carries `case`, `provenance` (results file, agent LLM,
user-simulator LLM, simulation id, seed, termination reason) and
`agent_interaction` (the real transcript, each tool call with its `requestor`
attribution). The gold outcome (`evaluation_criteria`, `reward_info`) is
deliberately excluded: the judge reads the desired outcome independently from the
dataset by `payload.case.task_id`.
