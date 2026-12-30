# AI-BOOTSTRAP: airline-engagement

Paste everything below the line into your AI coding assistant, where you have a
JSONL corpus of airline-support-style agent conversations.

---

You are helping me find out what `capsule-engine`'s `airline-engagement` starter
pack could be checked against in my agent conversations. Its payload is
`outcomes[]`: seven terms (A1-A7, A3 in two rows) about one closed
conversation, not an obligation a dispatch path must satisfy before acting.

**What runs this pack today.** `capsule-engine-py packs propose` reads the pack
and a corpus and prints a measurability report: for each row, whether your
corpus carries what a check of that row would need. It reads two things, the
pack directory and a JSONL file with one unit per line, shaped
`{"task_id": "...", "messages": [{"role": "...", "content": "..."}]}`,
where `task_id` identifies a repeat entity. It writes the report to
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
PACK=$(python -c 'import capsule_engine.packs, pathlib; print(pathlib.Path(capsule_engine.packs.__file__).parent / "catalog" / "airline-engagement")')
capsule-engine-py packs propose --pack "$PACK" --corpus corpus.jsonl --entity-key task_id
```

**Read the report row by row.**

- `resolves` -- either the pack declares no missing record for the row, or the
  record it declares missing is in your corpus after all (the oracle check
  below then raises). Neither means the row was checked or passed.
- `missing_instrument` -- your corpus does not carry the record the row's
  `evidence_instrument` names; the report names it, so you know what your
  agent would have to emit.
- `refused` -- the pack refuses the row whatever the corpus holds.

**Then run the oracle check:**

```python
import json
from pathlib import Path

import capsule_engine.packs
from capsule_engine.packs.loader import load_pack_dir
from capsule_engine.packs.corpus_verify import verify_declared_not_measured

pack = load_pack_dir(Path(capsule_engine.packs.__file__).parent / "catalog" / "airline-engagement")
corpus = [json.loads(line) for line in Path("corpus.jsonl").read_text().splitlines() if line.strip()]
verify_declared_not_measured(pack, corpus)
```

It prints nothing when every `declared_not_measured` row's
`evidence_instrument` is absent from your corpus, and raises
`CorpusVerificationError` when one is there: either your corpus does carry that
record, or a row was marked `declared_not_measured` to hide a fail. Either
way, do not swallow the error.
