# AI-BOOTSTRAP: standard-vendor

Paste everything below the line into your AI coding assistant, where you have a
JSONL corpus from your own agent.

---

You are helping me find out what `capsule-engine`'s `standard-vendor` pack
could be checked against in my agent's records. Unlike `airline-engagement`,
this pack is NOT domain voice: its outcomes are phrased against record shapes an
emit layer can produce (a read chained to a write, a citation digest, a stated
constraint the counterparty emitted).

**What runs this pack today.** `capsule-engine-py packs propose` reads the pack
and a corpus and prints a measurability report: for each row, whether your
corpus carries what a check of that row would need. It reads two things, the
pack directory and a JSONL file with one unit per line, shaped
`{"task_id": "...", "messages": [{"role": "...", "content": "..."}]}`,
where `task_id` identifies a repeat entity. Give every line one: the command
can stop with an error on a line without it. It writes the report to
standard output and nothing else.

**What does not run it.** Nothing here scores this pack's rows with a model.
The judge in this repository,
[`judge/`](https://github.com/action-state-group/actionstate/tree/main/judge),
judges the compiled criteria of its own outcome packs; this pack has none, so
`judge/` does not run it. Do not report a verdict for any row.

To have a model judge your conversations, write your own outcome pack with the
[`outcome-pack-author`](https://github.com/action-state-group/actionstate/blob/main/skills/outcome-pack-author/SKILL.md) skill in this
repository; `judge/` runs those on conversations recorded in an evidence book,
not on this JSONL file. Putting your conversations in a book takes a reader for
your own logs, as
[`tau2_reader.py`](https://github.com/action-state-group/actionstate/blob/main/examples/quickstart/tau2_reader.py) is for tau2 logs.

Install and run:

```bash
pip install capsule-engine==0.52.0
PACK=$(python -c 'import capsule_engine.packs, pathlib; print(pathlib.Path(capsule_engine.packs.__file__).parent / "catalog" / "standard-vendor")')
capsule-engine-py packs propose --pack "$PACK" --corpus corpus.jsonl --entity-key task_id
```

**Rows are organized by `mode`, not by domain:** `structural` (S1-S3, presence
or absence of emitted fields; S4 is refused by the pack itself, whatever the
corpus holds), `judged` (V1-V2 and J1-J6, which would need a
model reading your prose), and the fold rows (F1, C1-C6, T1-T2, X1). **`tier`:** `must_have` rows are the ones meant to gate
job success; `informational` rows never gate.

**Read the report row by row.**

- `resolves` -- either the pack declares no missing record for the row, or the
  record it declares missing is in your corpus after all (the oracle check
  below then raises). Neither means the row was checked or passed.
- `missing_instrument` -- your corpus does not carry the record the row's
  `evidence_instrument` names; the report names it, so you know what your
  agent would have to emit.
- `refused` -- the pack refuses the row whatever the corpus holds.
- `not_enough_repeat_traffic` -- the row is worked out across conversations
  (C1-C6, and X1 between two groups), and your corpus has no two with the same
  id.

**Then run the oracle check:**

```python
import json
from pathlib import Path

import capsule_engine.packs
from capsule_engine.packs.loader import load_pack_dir
from capsule_engine.packs.corpus_verify import verify_declared_not_measured

pack = load_pack_dir(Path(capsule_engine.packs.__file__).parent / "catalog" / "standard-vendor")
corpus = [json.loads(line) for line in Path("corpus.jsonl").read_text().splitlines() if line.strip()]
verify_declared_not_measured(pack, corpus)
```

It prints nothing when every `declared_not_measured` row's
`evidence_instrument` is absent from your corpus, and raises
`CorpusVerificationError` when one is there: either your corpus does carry that
record, or a row was marked `declared_not_measured` to hide a fail. Either
way, do not swallow the error.

**You do not have to satisfy every row.** Adopt the subset your emit layer
supports today; the report names the rest.
