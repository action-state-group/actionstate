---
name: evidencebook-report
description: Answer "what happened" from a person's or a node's evidence book at the right grade, name the grade, and offer the higher one. Narrated (the agent reads sealed records and talks), sealed and checked (an EvidenceBook report built, verified and sealed through capsulectl), or stamped (the History card and the receipt, which are never narrated). Thin on verbs, strict on grades.
---
# EvidenceBook report: three grades, named every time

A person asks their agent "what happened with the cleaner?", "how did my agent do this
month?", "make an EvidenceBook report", "send me the receipt". A Mesh node operator presses
the same questions as buttons. This skill decides which **grade** of answer the question
calls for, produces it with the verbs below and nothing else, says which grade it is in
the person's own words, and offers the next grade up whenever the answer carries a count
or might be passed on. It never produces a score, a grade letter or a percentage, and it
never states a number that is not read from a sealed Result or a signed derivation.

The three grades, and the words the person hears:

| Grade | What it is | The person hears | Shareable? |
|---|---|---|---|
| **1 · narrated** | the agent reads sealed records and answers in prose | "narrated by your agent, from your records" | no: for the person's own eyes |
| **2 · sealed and checked** | an Evidence Result sealed in the book, a page built from the verified bundle, the page's digest sealed; anyone verifies it offline | "sealed and checked: an EvidenceBook report" | yes: the page and the bundle |
| **3 · stamped** | the History card (a signed derivation as of a witnessed checkpoint) and the receipt (one deal's sealed records, both halves) | "stamped" | yes, by construction; these are what travel |

Grade 3 is never narrated: a question about one deal is answered by reading its receipt
and saying so. Grade 1 may be answered freely, under the rules below. Grade 2 is produced
only through the verbs, never written by the agent.

**Read the JSON.** Run `export CAPSULECTL_JSON=1` before the first command. It
matters when your tool runs a command in a terminal: a `capsulectl` that prints
plain lines there prints its JSON object instead, and an older one ignores the
variable. Output that is piped or captured is the same with or without it. A
command that prints text unless given `--json` still needs `--json`.

## The five verbs

Agent skills teach five verbs: **check**, **record**, **ask**, **verify** and **show**. This skill uses three
of them; asking and answering other parties is the deal skills' work, and judging a pack's cases is the
pack-author skill `daily-judge-and-close`'s.

| Verb | Grade | Command |
|---|---|---|
| show | 1 | `cll list`, `get --raw --output FILE`, `book reconcile` (read-only) |
| verify | 1, 2 | `verify --capsule FILE`, `verify --bundle`, `book report check` |
| record | 2 | `book result build`, `book report build --seal` (seals the page's digest) |
| show | 2 | the bundle, `book report build` |
| show | 3 | the receipt (`deal`), the History card (`deal standard-history card`) |

Two expert checks are not taught here; [references/expert.md](references/expert.md) keeps them for an operator:
resolving a judge pin by hand, and probing the holder's own responder as a stranger.

## Choosing the grade

1. The person asks about **one deal** ("the cleaner", "the bike sale", "that $40 lesson"):
   read the deal's records (grade 3) and answer from them. Offer "send me this receipt" as
   the stamped form. Never summarize a receipt as if it were a narration of memory.
2. The person asks **what happened over a period or a kind** ("how did my agent do this
   month", "did everything I approved go through"): grade 1, from sealed Results and
   derivations only. If no Result covers the period, say so: counts come from Results,
   and without one the agent can list deals but not total them.
3. The person says **"make an EvidenceBook report"**, "make it official", "I need to show
   this to someone", or a grade-1 answer contained a count or a judgment: grade 2, if a
   Terms Pack (an Evidence Contract) covers the question. If none does, run
   `python3 compiler/packs.py refuse` (or `require NAME` for a pack the person named,
   which exits 3 when that pack is missing or not compiled) and say its `say` sentence:
   it names the packs that exist by title and offers grade 1 or the History card (the
   person's checkpoints and receipts; no totals yet). It states no count.
4. Anyone **other than the holder** asks: this skill does not answer them. Evidence
   requests from other parties are answered by `book respond` under the share policy, by
   the deal skill (evidencebook `skills/deal`, `references/book.md`), never by narration.

After any grade-1 answer that states a count, or that the person says they will forward,
end with one sentence: **"Tell me if you'd like an EvidenceBook version of this: sealed,
checked, and the same page anyone can verify."** Say it once per answer, not per number.

## Grade 1: narrated

Verbs: `cll list`, `get --raw --output FILE` then `verify --capsule FILE` (never read a
record you have not verified), `book reconcile` (read-only), and the book's own served
derivations where the holder's host exposes them. A sealed Result is not a capsule, so
`get` does not return it: read it from its bundle once `verify --bundle` says `VALID`
(the Result is the root's statement). No record is sealed: reading is not a
consequential action.

Before the person sees a narration, run
`python3 judge/narration_check.py --narration ANSWER.txt --record ID=FILE ...` with
each record it cites. It checks the rules below against those records: every statement
cites a record, and every number is held by a record cited in the same sentence. Write
numbers as digits so the check can read them. A finding means rewrite the answer; it is
never delivered as it stands.

Rules that make a narration safe:

- **Every number is read, never computed.** A count comes from a sealed Evidence Result's
  `aggregate` or a signed derivation (the History card). If the question needs a number no
  Result holds, say "I can list them; I can't total them until a report is run", and offer
  grade 2.
- **Cite what you read.** Each statement names the record ids it rests on, as
  `[RECORD_ID]`, so the person can tap through to the receipt or the Result.
- **Say whose words they are.** A judge's reason is "the judge wrote"; a counterparty's
  half is "their record says"; the agent's own reading is "I read".
- **Label it.** The first or last line says "narrated by your agent, from your records".
- **Keep it in the room.** A narration is for the holder. It is never sent to another
  party and never attached to an offer.

## Grade 2: sealed and checked (the EvidenceBook report)

Preconditions, checked before any verb runs:

- A **pack** whose contract covers the question. `python3 compiler/packs.py list` names
  the packs in this repository, each with its title, compiled spec and card. A Mesh
  node's inference-deals pack reports on card `settlement`: no model judges it, and its
  window is the last 12 months of whole closed periods, so a report for any day of a
  week covers the same deals. A Muse personal-deals pack (intentions, approvals, both
  halves) is **not written yet**: an agent asked for an EvidenceBook report it would
  cover says so (`packs.py refuse`) and offers grade 1 or the History card.
- For a judged pack, the pack's **judge pin** resolves, as `daily-judge-and-close` requires;
  step 1's judge run resolves it (by hand: [references/expert.md](references/expert.md)).
- For a judged pack, the **contract the page is built with** is settled:
  `python3 compiler/published_contracts.py handoff --spec SPEC --capsulectl CTL --snapshot-dir RUN_DIR`
  prints the step 4 flags as JSON (`args`). A pack whose contract is published
  (`compiler/contracts/<id>/<version>.json` for its compiled `contract_ref`, such as the airline
  support and EU AI Act packs) gets `--contract <a snapshot of that file in RUN_DIR>
  --contract-digest <SHA-256 of its bytes>`, so the page reads each rule's tier as the
  rollup does: an informational rule is shown met or not met and never decides
  (capsule-viewer#1044). A pack with none published (`tau2-airline-policy`, `everyday-rules`)
  gets no flags and an untiered page, and so does a `capsulectl` whose `book report build`
  has no `--contract`, with a notice. It exits 2, and nothing is judged or sealed, when the
  published contract's requirements or tiers differ from the compiled pack, or the pack
  marks a rule informational and has no contract published or the `capsulectl` cannot take
  it. `report.sh` and `run_case_set.py` run this check themselves.
- The book profile is the holder's own (`--profile NAME`).

Steps, in order; each one's output is the next one's input. For the airline support and
EU AI Act packs, one command runs steps 1 to 5, with the spec `packs.py` names. When the
conversations are case books on the profile's shelf (`capsulectl book case list --profile NAME`
lists them; tau2 runs enter only this way), it is
`judge/run_case_set.py --profile NAME --spec SPEC --from FROM --to TO --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" --holder-checkpoint-key HEX --out RUN_DIR --seal --judge-backend live`,
which reports the period's case books as one Result (`HEX` is the profile's checkpoint public key).
When they are the profile's own book, it is
`judge/report.sh --spec SPEC --profile NAME --date FROM --to TO --out report.html --seal --judge-backend live`. `--judge-backend live` runs the pack's real judge (it
needs `TYPESAFE_API_KEY`, or `OPENROUTER_API_KEY` for TypeSafe's `jev-1.13` via OpenRouter, and makes model calls); the default `mock` backend is for demos
and tests, and its page says no model read the conversations, so it is never handed over
as a report. The command stops at the first refusal, and it hands over no page of this
run unless `report check` says `match` with the embedded evidence `VALID`. A page an
earlier run left is treated differently by each: `report.sh --seal` removes it at the
start, and `run_case_set.py` keeps it and names it in `run.json`
(`page_kept_from_earlier_run`; the page this run built is `page_of_this_run`, null
when it built none).

A report over case books for a pack with a customer id (tau2) is built for the person's own use with
`--subject-tier operator --subject-salt-file SALT`. When the person will hand the page to someone else (the person
hands it over; you never do), build it with `--subject-tier shared --subject-salt-file SALT --subject-share-id ID`.
SALT is the subject salt: at least 16 random bytes in a file kept outside the repository. Never print it, read it
aloud or hand it over. ID is a new id for each share (`python3 -c 'import secrets; print(secrets.token_hex(16))'`);
never reuse one. `run_case_set.py` and `report.sh` take the same flags. A shared build refuses `--payloads selected`,
`--attach-input-originals` and `--cases person=ID`, and a profile without case books. Hand over only the page it built
(`run.json` and the logs are yours). A handle is pseudonymous: it names a contact within one share, not outside it.
A fresh share id gives a contact a different handle in each share, so a handle alone joins nothing across shares.
Copies of one report stay linkable through their shared records, so someone holding two copies of the same report can
match a contact across them.

A pack that declares a calendar view (the airline support and EU AI Act packs, whose
views `compiler/chart_views.py` lists) is reported only through one of these two
commands, never by steps 2 to 4 by hand: its Result is sealed over the calendar's
dataset plan and its page built with `--charts`, which only they do. Each command
draws the calendar or stops and hands over no page; it never builds the page without
the calendar, which would read "Days not recorded" for days the book recorded
(Steven's ruling on capsule-viewer#801: days not recorded are shown as such, never
inferred; Sherlock2's answer on evidencebook-skills#916: such a run stops):

- A `capsulectl` without `book record append rows` or without `book report build --charts`
  is refused before anything is judged or sealed, naming what it lacks and capsulectl
  v0.1.7, the first release that writes the calendar's rows in one call.
- A build whose viewer refuses the calendar (`view-window-not-months` for a week or an
  open month, `must be a list of groups` for an empty lane, both from a capsulectl older
  than v0.1.5) stops the run, naming v0.1.7; it is never rebuilt without the calendar.
- Calendar rows that landed in two books (the store's window rolled during the run)
  stop the run; a rerun seals them in the current window.

The run records which way the page went: `run.json`'s `calendar` (`run_case_set.py`)
and `calendar.json` in report.sh's run directory read `drawn`, or say why there is no
calendar.

For a Mesh node's inference-deals pack the one command is
`judge/report.sh --spec packs/inference-deals/compiled/compiled.json --profile NAME --date DAY --out report.html --seal`,
adding `--period-policy FILE` with the node's own `period_policy` when it is not the
pack's default. It takes no `--to` and no judge flags: the window is the last 12 months of
whole closed periods ending at the last period boundary on or before the end of `DAY`,
and a `DAY` whose window would end after now is refused. In place of step 1 the pack's evaluator
(`compiler/evaluators/inference_deals.py`) decides every row from the node's own records,
with no model; steps 2 to 5 are the same.

1. **Judge.** Run the pack's judge over the period's cases exactly as
   [`../daily-judge-and-close/SKILL.md`](../daily-judge-and-close/SKILL.md) does
   (`judge/run_daily.py` for the cron packs, `judge/judge_bundle.py` for
   `everyday-rules`). Days already judged are not re-judged. The outcome is an Evidence
   Result v0 document whose claims cite the sealed `clause-report/v1` records.
2. **Seal the Result.**
   `capsulectl book result build --profile NAME --result RESULT.json --contract <pack_id>@<version> --out RESULT.sealed.json --capsule-out RESULT.capsule.json`.
   It refuses a Result whose headline numbers do not recompute from its claims, or that
   cites a record the book does not hold. A refusal is reported verbatim; the skill never
   edits the Result to get past it.
3. **Build the bundle.** Disclose the Result record and its closure with the `capsulectl`
   core skill's bundle verb, under the holder's disclosure policy. The bundle must verify
   `VALID`; `INCOMPLETE` or `INVALID` stops here and the person is told what is unmet.
4. **Build and seal the page.** For a judged pack, put its `contract-report/v1`
   opt-in on the bundle, then build from that bundle with the pack's own words
   (no record signs them; the verdicts and counts come from the signed claims):
   `python3 compiler/wire_presentation.py --bundle BUNDLE.json --presentation packs/PACK/compiled/presentation.json --out WIRED.json`
   `capsulectl book report build --profile NAME --bundle WIRED.json --card CARD --presentation PRESENTATION.json --wording packs/PACK/compiled/wording.en.json --wording-digest "$(cat packs/PACK/compiled/wording.en.sha256)" --out report.html --seal`
   Any other pack:
   `capsulectl book report build --profile NAME --bundle BUNDLE.json --card CARD --presentation PRESENTATION.json --out report.html --seal`.
   Not for a pack that declares a calendar view: its page is built only by
   `run_case_set.py` or `report.sh` (above), which draw the calendar or stop.
   For a judged pack, add the `args` the contract check before step 1 printed
   (`--contract FILE --contract-digest SHA256`), when it printed any.
   `--card` is the pack's card (table above). `--presentation` carries only a display
   name, a logo as a `data:image/` URL, and a title; nothing else goes in it. `--seal`
   writes the page's SHA-256 into the book and checkpoints it. Never deliver a `--dry-run`
   page: it is marked draft, mints no permalink and is never sealed.
   The **wording pack** (`aac.wording-pack/v0`: consumer/en for a person, the node
   operator's pack for Mesh) is applied through the SDK's `report.View.Wording`
   (`evidencebook/report` v0.2.0). On the command line it is `--wording FILE
   --wording-digest SHA256` (in capsulectl-book v0.1.0-rc46: `book report build --help`
   lists it), and `judge/report.sh` takes the same two flags, checking the file and
   its digest before it writes anything to the book. For a Mesh node's settlement page
   the pack is `compiler/wording/inference-deals-settlement-en.json` (its digest is beside it in
   `compiler/wording/inference-deals-settlement-en.sha256`); with `--wording` on the
   deterministic (evaluator) pack, such as inference-deals, report.sh also adds the
   `contract-report/v1` opt-in to the bundle, because the contract report is the view
   that reads the pack's row words. A
   pack the viewer refuses is dropped and the page still seals and checks `match`, so
   when you hand over a worded page, read its text: the pack's row labels must be on
   it and the line "The wording pack supplied with this page was refused" must not
   (`judge/tests/fresh_env_deals.sh` does this). A worded page gets no permalink, by
   design: the permalink would carry the bundle without the words.

   A settlement page embeds no record payload, so it is the one to hand over. For the
   inference-deals pack report.sh also writes `<out>-owner.html`, the owner's own page with
   the full records: never attach, send or publish it. A settlement page built before this
   (actionstate#2908) holds amounts, models and the other side's node id even with receipts
   off; tell the person not to forward one.
   For a settlement report, step 6 hands over the page alone, never the bundle: the bundle
   holds every record.
5. **Check.** `capsulectl book report check --profile NAME --page report.html` must say
   `match`. Anything else (`mismatch`, `no sealed record`, `not covered by a checkpoint`)
   is reported verbatim and the page is not handed over.
6. **Hand over** the page and the bundle together, with one sentence: "Sealed and
   checked. Anyone can verify this page offline without us; `report check` proves it is
   the one your book sealed." Say which pack and which window it covers.

What grade 2 can and cannot do today: the page is the contract report (the Result's
rows and statuses, grouped, in the wording pack's words). A report shaped by the person's
own question (a plan over a chosen dataset, with the plan and dataset digests sealed) is
the ad-hoc path, not built yet (capsule-viewer#81–#83, evidencebook#107). The skill
does not promise it.

## Grade 3: stamped

- **The receipt**: one deal's records as the holder holds them (the approval, the one-way
  action, the settlement object, the close, the counterparty half as received, the
  witness receipts). "Send me this receipt" exports the deal root's disclosed bundle.
  "Show me the other side's receipt" shows the counterparty half as received, labelled so.
  A receipt whose other side is missing is "your receipt only"; the skill never calls it
  agreed.
- **The History card**: the one commerce card, `standard_history`, a signed count of the
  holder's deals as of a witnessed checkpoint (`deal standard-history card`). Its continuity
  proof, `history_card/2`, carries checkpoints, receipts and consistency proofs and no
  counts. A Mesh node's service card (`service_history`) and its liar-catch checks are
  Mesh's own exception, not a second commerce card. "Show me what they see" is an expert
  probe ([references/expert.md](references/expert.md)). The card is never typed by the agent.

## Every action seals a record

Steps 2 and 4 (with `--seal`) are primary actions: running them is the record. Step 1
seals its reports as `daily-judge-and-close` does. Steps 3 and 5 and every grade-1 read
seal nothing. Any other action this skill takes (an expert check from
[references/expert.md](references/expert.md), such as a judge pin resolved on its own) is
sealed with `judge/skill_action.py` as a `skill-action/v1` capsule, digests only. A seal
that fails is reported as `evidence unavailable` and the skill stops before the next
consequential step.

## What this skill never does

Compute, estimate or round a number. Show a score, a grade letter or a percentage. Present
a narration as sealed, or a draft page as a report. Pick a pack the question does not
match, or judge days a prior run sealed. Share a narration, a receipt or a report with
anyone but the holder. Edit a Result, a page or a wording pack to get past a refusal.
Answer another party's evidence request.

## Status, 2026-10-29

Shipped: `capsulectl book result build`, `report build --seal`, `report check` on
in the `capsulectl-book` plugin of published `capsulectl` releases; `evidencebook/report` v0.2.0
with `View.Wording` and `View.ContractReport`; the judged packs above with their judges;
the Mesh inference-deals pack (`compiler/evaluators/inference_deals.py`, no judge, run end
to end by `judge/tests/fresh_env_deals.sh`, which also runs `judge/report.sh --seal`);
`judge/run_case_set.py --seal` over case books, `compiler/packs.py` and
`judge/narration_check.py`, run end to end by `judge/tests/fresh_env_report.sh`.
Not yet: a Muse personal-deals pack; the ad-hoc report path. The skill states each gap to the person instead of
working around it.
