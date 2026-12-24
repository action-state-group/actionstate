# The skills tree (imported from evidencebook-skills)

This README came with the import of the evidencebook-skills repository (evidencebook#1292), whose history is kept in this one; its paths are this repository's. Its folders are `compiler/` (pack tooling), `judge/` (judged rows, daily and weekly runs, calibration), `packs/`, `skills/`, `examples/` and `vectors/skills/`.

The skills and scripts that author, judge and report outcome packs over recorded agent runs.
A person goes from a **value proposition** to a judged report with one skill,
[`outcome-pack-author`](../../skills/outcome-pack-author/SKILL.md): an agent drafts one editable
`pack-source.yaml` from the value proposition and a named source of recorded runs, the person
edits it, and `capsulectl book pack compile` and `compiler/evidence_contract.py` compile it (no model).
`judge/report.sh` judges it and builds the page.

The recorded runs are a book of agent interactions, read through the Capsule CLI. A plain dataset
(e.g. a customer-service task set) is first **backfilled** into a book as Capsules and then judged
the same way.

## Setup

The scripts here are Python (3.10 or later) and need their libraries (`rfc8785`, `pyyaml`, `jsonschema` and the
Jev judge client among them). From a checkout of this repository:

```
python3 -m venv .venv && source .venv/bin/activate
pip install -r scripts/skills-requirements.txt
```

Without it, `python3 judge/run_case_set.py --help` stops with `No module named 'rfc8785'`.

## Contents

- [`examples/quickstart/RUNBOOK.md`](../../examples/quickstart/RUNBOOK.md) — zero to a verified outcome
  report: one set-up command, then tau2 conversations into case books, two packs, and
  sealed report pages that verify offline.
- [`skills/`](../../skills/) — every skill in this repository, one directory each, with
  its `SKILL.md` and an `AGENTS.md` copy. [`skills/README.md`](../../skills/README.md)
  lists them.
- [`skills/outcome-pack-author/SKILL.md`](../../skills/outcome-pack-author/SKILL.md) — the authoring
  skill (draft `pack-source.yaml`, validate, compile, judge).
- [`docs/skills/retired-evaluation-records.md`](retired-evaluation-records.md) — the
  `case-evaluation/v1` and `evaluation-summary/v1` records of the retired agent-run evaluation
  bundles.
- **Supported Terms Packs** (four; every other pack in `packs/` is an example):
  `everyday-rules` (13 judged rows, run after the fact only: no live flow can ask for one),
  `inference-deals` (a Mesh node's paid exchanges, recomputed with no model),
  `sticker-sale` (a seller's three sticker-sale rows, recomputed with no model) and
  the `agent-activity-starter` report spec
  ([`compiler/specs/agent-activity-starter.yaml`](../../compiler/specs/agent-activity-starter.yaml)):
  three yes/no checks answered from the messages sealed in each agent task
  record, no model. They show that each record has its request, a result for every action and a
  final reply, not that the task went well. A record that is missing or cannot be read is "cannot tell", not "no", and a
  task that made no tool call does not apply. The ARD demo's packs hold placeholder
  values and are not Terms Packs to adopt: its two admission packs, the buyer's
  [`packs/ard-demo-buyer/`](../../packs/ard-demo-buyer/) and the sellers'
  [`packs/ard-demo-seller/`](../../packs/ard-demo-seller/), and its deal terms pack,
  [`packs/ard-demo-deal-terms/`](../../packs/ard-demo-deal-terms/). Each demo offer names the
  deal terms pack; the demo does not evaluate it. Its disclosure pack,
  [`packs/ard-demo-disclosure/`](../../packs/ard-demo-disclosure/), says what each demo seller answers and to whom; it
  compiles to the `policy` member that evidencebook's
  [disclosure pack profile](https://github.com/action-state-group/evidencebook/blob/main/docs/disclosure-pack-profile-v0.md)
  defines, and both sellers sign that compiled member.
- [`packs/`](../../packs/) — Terms Packs (packs), each with its source and compiled files together and
  listed, with its digest and its `supported` or `example` label, in
  [`packs/catalog.json`](../../packs/catalog.json) (`compiler/check_catalog.py` checks it in CI). Each pack's hand-editable
  `pack-source.yaml` (`airline-support-outcomes`, `eu-ai-act-obligations`,
  `everyday-rules`, `inference-deals`, `sticker-sale`). `capsulectl book pack compile` compiles a
  judged pack into these files:
  `compiled.json`, the contract the run scripts read, with the pack's `title`
  for report titles (`PACK_TITLES` in the compiler, outside the pack source so
  naming a pack never moves its judge pin); `judge-prompt.md` and
  `axes.json`, which `judge/judge_pin.py` hashes into the judge pin; and
  `presentation.json`, the bundle presentation extension a report viewer
  renders (nothing in this repository reads it). `airline-support-outcomes` and
  `eu-ai-act-obligations` compile to `packs/<name>/compiled/` and run through the two cron
  skills. A person may re-grade a clause report those skills sealed from a
  judge's verdict with `judge/regrade.py`; the regrade sits beside the report
  and never replaces it
  ([`docs/skills/judge-report-and-regrade.md`](judge-report-and-regrade.md)).
  `everyday-rules` compiles to `packs/everyday-rules/compiled/` and is
  judged with `judge/judge_bundle.py`, not the skills. Beside each Result it
  writes a judge sidecar, `<result>.judge.json` (format `judge-sidecar/v1`,
  described in [`docs/skills/jev-judge.md`](jev-judge.md)), recording which rows
  the judge was sent.
  `buzz-moderation-rules` is six community rules that give a human moderator advice on one
  reported message; it blocks nothing, and no judge is chosen or has been run for it.
  [`claims-outcomes`](../../packs/claims-outcomes/README.md) is an example over fictitious insurance claims: three
  rows recomputed from each sealed decision record and one judged row; it does not check duplicate claims.
  `inference-deals` (a Mesh node's come-through terms, card `settlement`) is a
  deterministic pack: it names an `evaluator` instead of a judge, compiles to
  `compiled.json` alone under `packs/inference-deals/compiled/`, and
  `judge/report.sh` runs `compiler/evaluators/inference_deals.py` over the
  node's book for a window of whole closed periods. No model runs.
  `sticker-sale` is a deal terms pack (`scope.kind: deal`, compiled by `capsule-engine pack compile`, built from `engine/go`):
  a seller's three sticker-sale rows, all recomputed by
  `compiler/evaluators/transaction.py` from each sale's own records. That
  evaluator is about transactions, not stickers: `packs/coffee-beans-sale` is a
  second example pack over it for different goods. It stays apart from
  `inference_deals.py`: that one reads a Mesh node's sealed capsule records
  over whole closed periods, this one a flat record per sale, so they share no
  inputs and no code. Terms Pack
  Studio's `compiler/studio/terms` (`init`, `readiness`, `lint`, `test`, `run --dry-run`, `verify`,
  `compare`, `publish`, `history`, `checkout`, `studio`) and the [`terms-pack-author`](../../skills/terms-pack-author/SKILL.md)
  skill author, rehearse and publish it; `run` writes only into the workspace it is given (`init` starts a workspace pack from past
  sales with a field census and a readiness table of each term; `lint` and `test` refresh that table). The workspace
  also remembers the dataset and keeps one history line per pack digest, so another agent or a shell continues from the
  folder, and undo is `checkout` of an earlier digest, `run`, then `compare` of the two digests; no verb keeps an
  authoring transcript (`keep-transcript` is the opt-in, private copy).
  Every pack is one `pack-source.yaml`, told apart by `scope.kind` (admission, deal,
  conduct, live, and the report kind, `after_the_fact`; a pack source with no
  `scope.kind` is refused). [`compiler/schemas/pack-source.schema.json`](../../compiler/schemas/pack-source.schema.json)
  is its JSON Schema: `terms lint` checks any kind against it and names the field
  that breaks it, then runs the kind's cross-field rules. `terms test` runs the met
  and not-met case of every row: a deal pack's by its evaluator, any other kind's
  from `fixtures/two-case.json` beside the pack. An admission pack's cases are decided
  by a capsule-engine binary (`--engine PATH` or `$CAPSULE_ENGINE`, optionally pinned
  with `--engine-commit`), an evaluator pack's (`inference-deals`) by its evaluator over
  the records the case carries (`{"records": [...], "date": "YYYY-MM-DD"}`; the
  `not_met` cases of the two served rows are edited copies of sealed records, not themselves sealed, since the
  evaluator reads fields and never verifies a seal), and
  each row says what decided it (`decided_by`, with the engine's commit or the
  evaluator's digest). A live pack's cases are decided by the Python capsule-engine CLI's `packs evaluate` (`--live-engine PATH` or `$CAPSULE_LIVE_ENGINE`). That CLI reports the same version number for a release and for later commits on main, so the version alone cannot name a source build. An install from a package index is named by its version. An install from git is named by the commit pip recorded, with the version beside it. An install from a local directory (editable or not), an archive or a wheel file records neither, so it is not used. `--engine-commit` (at least 7 characters of the commit) refuses any engine, admission or live, not built from that commit. A judged pack's cases run only with `--judge live`, which spends
  money: each case is one call to the pinned judge (two per row, each made once), using `TYPESAFE_API_KEY`, or
  `OPENROUTER_API_KEY` for TypeSafe's `jev-1.13` via OpenRouter, and the row reports the judge, its model, route and
  instruction digest, and the calls made and their cost when the route reports it. A report case is
  `{"conversation": [{"role": ..., "text": ...}]}`. Without the flag or a key, a judged case is not run. An admission binary whose build revision is unknown is not used. A case
  that cannot run is reported `evaluated: false` and `passed` is `null`; nothing unrun
  is ever reported passed. `terms test` then exits 3, not 0: 0 means every case ran and passed, 1 that one failed or the pack is invalid, and 3 that none failed but some did not run.
  A `conduct` pack is private: it is judged only for its owner and nobody else receives
  or adjudicates it. Keeping it out of a counterparty's scoped bundle is enforced where the bundle is built: the evidencebook library refuses it (evidencebook#412), and `capsulectl` applies that refusal to `bundle` and `disclose` (evidencebook#414) from its next release, for the Results of the conduct packs it is told about; covering every record type and finding the packs by itself is tracked in evidencebook#418. This repository does not enforce it.
  `admission-baseline` is an admission pack (`scope.kind: admission`,
  [`docs/skills/admission-pack-profile-v0.md`](admission-pack-profile-v0.md)):
  the policy a relying party runs before an act, over what it received about a
  counterparty, giving GO, ASK, LIMIT or NO. It compiles to its Evidence
  Contract and `pack-definition.json`, the JCS artifact capsule-engine's
  evaluator pins and reads (committed in `compiled/`). Its `fixtures/cases.json`
  are run there. It is not a report pack. As shipped it trusts only placeholder names, so every real
  counterparty whose deal needs a History card (tier T1 and up) gets LIMIT at best, never GO: before you use it (or
  `admission-muse-buyer`), put your own names in its `trust_roots` and recompile it in place in a checkout of
  this repository, as its [README](../../packs/admission-baseline/README.md) says. `admission-muse-buyer` is the same
  profile for a Muse buyer: no platform rows, and the person's own settled deals
  lift a merchant that served no card to GO in T1 only (profile §4.1).
- [`compiler/contracts/`](../../compiler/contracts/) — published Evidence Contracts, one file per
  version at `compiler/contracts/<id>/<version>.json`. A pack source or a report spec
  stays the authoring form; `compiler/evidence_contract.py` compiles it to an
  Evidence Contract v0 document (agent-action-capsule interop profile §11.3)
  with one requirement per row, and a Result cites it by `contract_ref`
  (`<pack_id>@<pack_version>`, or a report spec's `<id>@<version>`). A
  published contract never changes: any edit that changes the compiled
  contract, a row's label or judge question included, needs a new version
  (`evidence_contract.py publish` writes it), and a CI check
  (`.github/workflows/contracts.yml`) fails a pull request that modifies or
  removes a published file.
  The contract states each row's rule, not its presentation wording.
- [`examples/`](../../examples/) — a self-contained demonstration, **not** compiler input. It holds
  `examples/quickstart/` (the outcome report runbook, `RUNBOOK.md`, and its `setup.sh`),
  `examples/ard/` (the ARD deal demo), `examples/slides/`,
  and `examples/backfill/` (a general provenance-mode builder for a source export; tau2
  runs enter through `examples/quickstart/tau2_reader.py` and `capsulectl book backfill run`). The compiler ignores this folder when compiling.

## Report from records: one command to `report.html`

Two commands turn records already in a book into a rendered report, either a
**judged** report (Jev against a compiled pack's rubric) or a **no-judge**
report (every claim computed deterministically from the sealed records
themselves, via a declarative `report-spec/v1` YAML, `judge/report_spec.py`).
`--spec`'s own content picks the path; nothing else to choose:

- `judge/run_case_set.py` reports over the **case books** on a profile's shelf,
  one book per ticket, as one Result. This is how tau2 runs enter
  (`examples/quickstart/RUNBOOK.md`, step 7; `judge/tests/tau2_book.sh` has the steps).
- `judge/report.sh` reports over **one producer's own book** of conversation
  records, by the day they were appended.

```console
# case books, no judge -- a report-spec/v1 YAML, e.g. compiler/specs/tau2-airline-no-judge.yaml
$ python3 judge/run_case_set.py --profile tickets --spec compiler/specs/tau2-airline-no-judge.yaml \
    --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" --holder-checkpoint-key HEX \
    --out RUN_DIR --seal

# case books, judged -- a compiled pack contract; --from/--to choose the cases of a UTC period
$ python3 judge/run_case_set.py --profile tickets --spec packs/eu-ai-act-obligations/compiled/compiled.json \
    --from 2026-11-01 --to 2026-11-30 \
    --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" --holder-checkpoint-key HEX \
    --out RUN_DIR --seal

# one producer's book, judged -- e.g. packs/airline-support-outcomes/compiled/compiled.json
$ judge/report.sh --spec packs/airline-support-outcomes/compiled/compiled.json \
    --profile BOOK --date 2026-10-01 --out report.html --capsulectl capsulectl

# one producer's book, judged, EU AI Act obligations -- the contract-report page, with transcripts
$ judge/report.sh --spec packs/eu-ai-act-obligations/compiled/compiled.json \
    --profile BOOK --date 2026-10-01 --out report.html --capsulectl capsulectl \
    --attach-input-originals --title "EU AI Act obligations: airline support agent"
```

Every path converges on the same tail (`capsulectl book result build` → checkpoint →
`disclose` → `book report build`). On the judged path the pack's compiled
`presentation.json` is wired onto the bundle (`compiler/wire_presentation.py`):
the empty `contract-report/v1` opt-in, plus the chart views where the pack
declares them. The page is built with the pack's own words,
`compiled/wording.en.json`, an `aac.wording-pack/v0` pinned by the digest in
`compiled/wording.en.sha256` and laid over the viewer's own words
(`book report build --wording --wording-digest`). `report.sh` and
`run_case_set.py` pass it by default; `--wording FILE --wording-digest SHA256`
replaces it whole. The viewer draws a pack's words only for the contract the
pack names (`report.contract_ref`), and a requirement with no words still shows
its ref and verdict. The words are the producer's presentation, never evidence:
no record signs them, and every verdict and count comes from the signed claims.
A report sealed with an earlier display block (`outcome-report/v1`,
`eu-ai-act-obligations-report/v2`), whose Result pins the block's digest as
`x-presentation-digest`, can still be checked with `wire_presentation.py label`.
`rollup_day.py --subject-tier operator|shared` adds a pack-namespaced `x-<pack_id>` member to each
day Result with what a viewer's "Same customer in this report" page draws
(`judge/subject_history.py`, evidencebook-skills#89): per conversation request labels (a closed
list, in the order of the agent's tool calls), a USD band (`e+N`), the halves present, a salted
customer handle and `follow_up_of`. The salt (`--subject-salt-file`) is never written. The `operator`
tier salts the handle per pack; the `shared` tier salts it per share (evidencebook-skills#93) under
`--subject-share-id`, an id picked fresh for each share, so two shares give one customer unrelated
handles (`handle_scope.salting: "per-share"`), so a handle alone joins nothing across shares.
Case ids stay the same in every share of one report.

**Build a shared copy.** `report.sh` and `run_case_set.py` take `--subject-tier operator|shared`,
`--subject-salt-file` and `--subject-share-id` (evidencebook-skills#950) when they build a report over case
books. Your own copy is `--subject-tier operator`. A copy you hand to someone else is `--subject-tier shared` with a
new share id for that share (`python3 -c 'import secrets; print(secrets.token_hex(16))'`); never reuse an id. The
subject salt is at least 16 random bytes in a file you keep outside this repository (for example
`~/.config/evidencebook-skills/subject-salt`, mode 0600); no output holds its bytes or its path.

**What a shared build refuses**, before anything is judged: no salt or share id, `--attach-input-originals`,
`--payloads selected` and `--cases person=ID`, each of which can put a customer's own id in the copy. A shared build
needs a profile with case books and is refused otherwise, because the rollup path's bundle carries each
conversation's full text.

**What a handle does.** A handle is pseudonymous: it names a contact within one share, not outside it. Each share gets
its own handles, so a handle alone does not follow a contact from one share to another. Two copies of the same report
still carry the same cases and records, so whoever holds both can match a conversation across them, and with it the
contact's two handles. The script cannot tell whether a share id is fresh: a reused id gives both copies the same
handles.

**What to hand over.** The page only: `run.json` and the run's logs are yours, and can quote a conversation when a
judge fails.

`--subject-facts` supplies `follow_up_of` (a `references[]` cite) and halves (from the bilateral
records); they are validated, never inferred. Synthetic fixtures: `vectors/skills/subject-history/`.
`rollup_day.py --day-record` adds a `day_record` section beside it in the same `x-<pack_id>` member
(`judge/day_record.py`, evidencebook-skills#95): per case the request labels, USD band and per-term results
(`{id, tier, verdict}` in the contract's clause order), the run's `judged_at` (`--generated-at`), and the
`spans` (`routed_action` and `incident_flag`, start and end) with `lane_totals`. `--day-spans` supplies the spans
from the records the caller read; they are validated, never inferred. The multi-day merge joins the cases and
spans and recounts the totals.
`report.sh --attach-input-originals`
carries each conversation's full transcript in the bundle (off by default: it
discloses the raw conversations, not only digests). `report.sh --date`/`--to` take a day range; more than one
day's `result-v0-*.json` is merged into one Result v0
(`judge/merge_results.py`) before the tail runs. See
`judge/report_spec.py`'s own module docstring for the full report-spec
shape (sources, grouping, metrics, threshold/forall claims), and
`compiler/specs/tau2-airline-no-judge.yaml` /
`compiler/specs/mesh-llm-settlement-draft.yaml` (a labelled DRAFT, pending
mesh-llm's own export format) for two worked examples. `--profile` names an
already set-up profile; neither command seals source records into it. This repo's
own tau2 demo data goes onto a profile's shelf as case books (`profile create`,
`book window init --period none`, `store init`, `examples/quickstart/tau2_reader.py rows`, `capsulectl book backfill run
--case-books`, `tau2_reader.py cases --pass`, `capsulectl book case publish`:
`judge/tests/tau2_book.sh` has the steps).

## Boundaries

`pack-source.yaml` is the only editable source of a pack's criteria. Compiled files are outputs:
fix the source and compile again, never patch them. The agent drafts the source; no helper
programs, runners or scripts are generated. Operator-side data-prep and demonstrations (the
`examples/` folder) may live in this repo but are not inputs to a pack and are ignored when
authoring one.
