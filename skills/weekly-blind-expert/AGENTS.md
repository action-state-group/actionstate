---
name: weekly-blind-expert
description: Cron-run, once per week. Draw a stratified sample of the week's judged cases, present them to the rater the user designates, blind to the judge's verdict, and seal the calibration summary and the week's Close. Who rates is the user's responsibility; the designated rater's ratings are the approval point.
---
# Weekly blind-expert audit

> **Pack-author skill.** For whoever writes and runs a Terms Pack (an Evidence Contract), not for an agent
> buying, selling or adjudicating; the agent skills teach only five verbs (check, record, ask, verify, show).
> This skill keeps its authoring commands.

Compiled per pack by `capsulectl book pack compile` from the `pack-source.yaml` that `outcome-pack-author` drafts; this file is the template the
compiler specialises, not something a customer edits by hand. Runs weekly, and
**pauses for the rater the user designates** — it is the one point in the whole cron contract
that waits on a rater, and that rater's ratings are the approval. Who rates is the user's
responsibility, not this skill's; the word "expert" in the skill's name is historical, and the
rater's role and qualification are the user's or the rater's to state, never this skill's to fill in. This skill never fills a rating in on the rater's behalf, never infers a rating from a timeout, and never proceeds past the sample
with fewer ratings than were drawn without reporting the shortfall.

Runnable with `capsulectl` built from `capsule-evidence` main and its `capsulectl-book` plugin, over the
same book profile as the daily skill: the clause reports are in the case books of its case shelf,
and everything this skill seals (the manifest, ratings, summaries, its skill actions and the week's
Close) goes in the profile's own book. Set that profile up with one book and no window,
`book window init --profile NAME --period none` and then `store init --profile NAME`, so every
ended week can close, including one that spans two months, and `cll list` reads the whole book.
The quickstart judges more than one pack into the same case books: run this skill once per pack,
each with its own `--out`, because a packets directory holds one pack's sample for one week and the
run refuses a directory that holds another's.
[`../../judge/run_weekly.py`](../../judge/run_weekly.py) performs exactly the steps
below for one week: without the designated rater's ratings it seals the sample manifest, writes the
blind packets and stops (exit 3); given them, it seals the ratings, the calibration summary
and the week's Close. `judge/tests/fresh_env.sh` runs it end to end on case books;
`judge/tests/stub_rater.py` is the deterministic test rater that rates the packets in place of a designated one.

**Read the JSON.** Run `export CAPSULECTL_JSON=1` before the first command. It
matters when your tool runs a command in a terminal: a `capsulectl` that prints
plain lines there prints its JSON object instead, and an older one ignores the
variable. Output that is piped or captured is the same with or without it. A
command that prints text unless given `--json` still needs `--json`.

## Verbs this skill may call, and nothing else

- `book window list` — first, whether the profile's own book is split by window; the run refuses a
  split one, and any other failure of the call, before it writes anything.
- `cll list` / `get` — the profile's own book, for the week's sealed `sample-manifest/v1`.
- `book case list` — whether the profile has a case shelf at all; an error stops the run.
- `book case set seal --cases all --payloads none` / `get` / `verify --capsule FILE` — resolve
  and authenticate the week's judged `clause-report/v1` records before sampling from them:
  the reports in the case books of the week's days (a case belongs to the UTC day of its first
  source row, the earliest source time among the rows imported into its book: the daily skill's day
  rule. A ticket imported weeks later belongs to the week it happened in, never the week it was
  imported, and is in that week's frame only once the daily run for its day has judged it) whose
  `contract` and `pack_source_digest` are the `--spec` pack's and that name a `judge_pin_digest`; another pack's
  reports are not in the frame. A recomputed
  report has no judge to calibrate, so it is skipped unverified and only counted in the run's
  log as `frame_unjudged_skipped`.
- Draw the sample per the contract's `sample_policy` (`per_stratum: N`, `stratify_by`, `seed`),
  reusing the deterministic rule this repo already specifies in
  `docs/skills/calibration-sampling-spec.md` (order each stratum by the hex of
  `SHA-256(u32be(len(seed)) || seed || report_capsule_id)`, break ties by capsule id,
  take the first `n` per stratum) — do not invent a second sampling rule for this
  skill. Seal the draw as `sample-manifest/v1` (frame, strata sizes, seed, exact rule,
  selected report ids) via `publish` **before** the rater sees any case — the
  manifest is what makes the sample unable to be cherry-picked or redrawn after the
  fact. Every later run of the week (`cll list` / `get` on the profile's own book) reads that sealed
  manifest and draws nothing, even when reports were added to the week since: the run given the
  ratings refuses when no manifest of this pack and week is sealed. Two manifests of one pack and
  week should never exist; if they do, the run names both capsule ids and stops: do not rate that
  week, and report it in an issue on this repository with both ids. A week paused before this rule
  (#841): its packets were named by case and its ratings file by `case_id`, so run the week again
  without ratings into a new `--out` (a pack with no `pack_source_digest` reuses its sealed manifest
  and writes the packets again, by `packet_id`, once its reports carry `reference_digests`; a week
  judged before #850 cannot be written again, as the next step says). This hits only a week drawn before #841 for a pack
  that has a `pack_source_digest`: its manifest cannot be told to be that pack's, so the run refuses
  it, and there is no way to rate that week yet; open an issue on this repository naming the week
  and the manifest's capsule id, and cite it where the week's result is reported.
- For each sampled report, assemble a blind packet from the source interaction and the same
  independently-sourced materials the judge used, transcript-blind as the judge itself required.
  Blindness depends on the reviewer receiving the packets directory and nothing else: the run writes
  it beside, never inside, its working directory, which holds the report capsules with their
  verdicts, and a reviewer can rate from it alone.
  - **What a packet carries.** The case (`agent_interaction`), the criterion's id (`clause`), its
    wording as the sampled report sealed it (`clause_claim`, the exact text the judge was asked
    against, never re-derived from the pack), the ratings the run accepts for it (`ratings`), and a
    `packet_id`, opaque to the reviewer, that the run maps back to the sampled report; the packet
    file is named by it, so two reports of one case are two packets. A packet **excludes** the
    report's verdict, rationale, axis judgments, stratum label, report id and judge pin.
  - **What the directory shares.** A `materials/` folder every packet names: `rubric.json` (the
    pack's `judge.axes`), `policy.md` and `booking_db.json` (the pack's `judge.reference_files`,
    named by role with the source file's suffix), each copied by content, and a `README.md` telling
    the reviewer what each rating means, how to send the ratings back, and that a packet's
    `clause_claim` governs where the rubric's text differs. The judge prompt is never copied (it
    restates every criterion). The run copies every reference file the pack names, and today's
    packs' are the public tau2 `examples/airline-data/`; the packets are a disclosure to the rater, a person or a model
    the user designates, so do not run this skill on a pack whose reference file is not public (customer or personal data) until
    the maintainers set a rule for that case.
  - **What is checked, before the sample manifest is sealed.** Each file handed out is the one
    judged: the rubric must have the SHA-256 each sampled report's `judge_pin.axes_digest` names,
    and each reference file the SHA-256 its `reference_digests` names (sealed on every judged report
    since #850, from a copy of each file read once per run, the copy every judge call of that run
    reads). Every sampled case is read too, so a week is never left with a sealed sample whose
    packets cannot be written.
  - **Refusals.** A report judged before #850 carries no `reference_digests`, so its week's packets
    cannot be written: the run says so and writes nothing. A pack whose `disclosure.suppress` names
    anything (it withholds part of a case from disclosures, capsulectl `bundle --suppress`) has no
    blind packets, since a blind check needs the whole case and the rule; an entry that is not a
    bundle member is refused too, and that pack's weeks have no blind check until its
    `disclosure.suppress` is empty. A packets directory that holds anything but this sample's
    packets and its `materials/` folder (a packet of another sample, from another pack's or week's
    run with the same `--out`, or any other file) is refused, so the directory holds exactly what the
    `blind-packets` record commits to.
  - **The run given the ratings.** Only the run without `--ratings` writes the directory. The run
    given the ratings leaves the packets the reviewer holds as they are (it needs no folder), so a
    week whose packets are out seals its ratings even when its packets could not be written again.
    It does need the successful `blind-packets` record of the sealed sample: a run stopped after the
    seal and before its packets has none, and its ratings are refused until a run without
    `--ratings` writes them. A `blind-packets` record written before ratings were sealed as judgments
    carries no digest per packet, so that week's ratings are refused the same way: run it without
    `--ratings` again, give the reviewer the packets it writes, and rate those.
- Present the packet to the rater the user designates (who rates is the user's responsibility);
  record their rating (`met`, `not_met`,
  `not_evaluable`, or `out_of_scope` when the contract allows it) as `human-rating/v1`
  (epistemic type `human_report`, which AAC's judge record family defines as asserted by a
  human: when the user's designated rater is not a person, the record still says `human_report`, and
  the report that cites it states who or what rated; `blind: true`), whose `case` cites the
  `clause-report/v1` Capsule it audits (`citation_purpose: rated_case`, the report's
  digest), via `publish`. The ratings file is `[{packet_id, rating, rated_at, rater_ref?, rater?,
  packet_digest?}]`, one entry per packet (`packet_digest` only when a packet was delivered with more
  than one content before `rated_at`; the refusal lists them); a `packet_id` outside this sample is refused. `rated_at` is when the rater
  rated the packet, as an RFC 3339 timestamp with a UTC offset (such as
  `2026-11-03T14:05:00-06:00`, to the microsecond at most), and the rating is sealed with that
  time: the time the reviewer states, sealed as given and witnessed by no one. The run never fills
  one in. A new rating without it is refused, as is one in the future or
  before the week's packets were first written. A rating sealed in an earlier run of the week
  stands: the same rating again seals nothing (its entry may leave out `rated_at`, or give the
  sealed time), a different rating or time is refused, and once the week's calibration summaries
  are sealed no further rating is added. Each rating carries the rater as an opaque principal reference
  (`rater_ref` in the ratings file, or `--rater-ref`), never a name; the run refuses a rating
  with neither. Each new rating also seals `rater {role, qualification, stated_by}`: the rater's role and
  qualification as stated, never verified, and who stated them (`rater`, or `designator` for the person who
  designated the rater, always when the rater is not a person). Give it in the entry's own `rater`, or for
  `--rater-ref`'s ratings with `--rater-role`, `--rater-qualification` and `--stated-by`. Neither text names or
  numbers the rater (no name, email, licence or registration number), and there is no rater id. A new rating
  without all three is refused; a rating sealed earlier without one stands. The report takes the role and qualification from the log's `raters` (or `graders` in
  `run_case_set.py`'s log), says who stated them, never calls them verified, and says there is no sealed
  statement where `rater` is null. A case counts toward agreement only when the rating and the judge's verdict are both `met` or
  `not_met`: `not_evaluable` and `out_of_scope`, on either side, are in neither k nor n.
  Optionally `--controller-bindings FILE` ({rater_ref: Controller Binding record file}) makes the
  week's `calibration-summary/v1` capsules cite the week's `sample-manifest/v1` (period, sampling policy) and the
  binding of each rater of that summary's pin, through the capsule's `References` by digest; the record bodies are
  unchanged. Re-running a week with a different bindings file seals different capsules, not the earlier ones again. A rater with
  no entry is cited for nothing, and a reader says that rater's book and controller are not in the bundle.

  A sealed rating cites, with `judged_from`, the `blind-packets` record that delivered its packet: the
  rater judged the packet as shown. That record holds one `packet-<packet_id>` input per packet, and the
  rating does not publish which. To find it, compute for each input digest `d` the JSON-DIGEST of
  `{"protocol": "evidencebook-skills/weekly-blind-expert/blind-v1", "packet_digest": d}`: the one equal to
  the rating's `judge_parameters_digest` is its packet. The rating's `case` names the rated report, and
  that report's own `judged_from` names the conversation.
- `calibration summarize REPORTS_FILE RATINGS_FILE` — reduce the week's ratings against
  the sampled reports they audit into **agreement as k of n per judge pin**, nothing more.
  The verb returns per-pin totals only, and owns which pairs count (met or not_met on
  both sides; `not_evaluable`, `out_of_scope` and unrecognized labels are in neither k
  nor n and come back as separate counts). The sealed `calibration-summary/v1` records
  (one per judge pin, k of n **per clause**, drift 0 of 0 until a drift check is run) are
  built by `judge/calibration_summary.py`, as `run_weekly.py` step 5 does: it gives the
  verb the raw reports and ratings of each (pin, clause) group, takes k and n from its
  answer and checks every answer before it seals the new human-rating records, the summaries or the
  weekly Close; the run's log carries each
  pin's excluded counts beside k and n. The drawn sample size and any
  shortfall are in the run's log, the sample manifest and the human-rating records (which cite
  the report they rate), not in the record; the step's skill action ties the summaries to the manifest.
  See the flag below — this is a deliberate, narrower output than this repo's own
  pre-existing calibration estimators.
- `book close --period week --date DAY --counterparty BOOK_ID [--peer FILE --peer-checkpoint-key HEX]`
  — seal the week's Close on the profile's own book, with the same counterparty and refusal rules
  as the daily skill: unilateral when no peer bundle is held. On the one-book store set up above,
  any ended week closes. The run refuses, before it writes anything, a week that has not ended
  (UTC) and a profile whose own book is split by window (`book window list`; a store made by
  `store init` alone is split by month): there `cll list` reads only the newest window and a week
  across two months can never close. A store's window cannot be changed, and evidencebook offers
  no way to keep such a profile working for this skill (evidencebook#1275): set up a new profile.

## `calibration-summary/v1` is k-of-n only

`calibration-summary/v1` is a `derived_metric` reporting agreement as k of n per clause for
one judge pin (the record cites the pin by digest). The drawn sample size and any shortfall are
reported by the run's log, the sample manifest and the human-rating records (which cite the
report they rate), not by this record (the step's skill action ties it to the manifest), and nobody computes an accuracy
score from it. The estimators in `docs/skills/calibration-sampling-spec.md` (`Â`, `p̂`, the
error rates) are marked superseded there; that document's sampling rule and blinding
rules still apply.

## Every action seals a record

`judge/run_weekly.py` seals one `skill-action/v1` capsule each for the week's frame
read, the blind packets handed to the reviewer (one digest over every file of the packets directory,
by path, never their content) and the
calibration summaries (tied to the sample manifest they summarize).
The manifest, each rating, one calibration summary per judge pin and the Close are their own
capsules. Any action run by hand seals one capsule too.
Seal it with `judge/skill_action.py`. That is one `skill-action/v1` capsule with
digests only (inputs, stdout, argv), never contents, paths, profile or environment.
For example:

```sh
python3 judge/skill_action.py --profile NAME --skill weekly-blind-expert --action calibration-summarize \
    --at 2026-09-27T23:59:59Z -- capsulectl calibration summarize SAMPLED.json RATINGS.json
```

`--at` fixes the capsule's timestamp, so a re-run with the same `--at` seals nothing
new. A failed action is sealed too (`outcome: failed`). If its record cannot be sealed,
the action reports `evidence unavailable` and the skill stops there. See
`docs/skills/skill-action-capsules.md`.

## Evidence policy

Every consequential action (the sample manifest, each human rating, the calibration
summary, the week's Close) must produce a record. A seal failure stops the run before
the next consequential step and reports `evidence unavailable`; it never infers that a
rating was given, or that the week closed, from the absence of its record. If fewer
ratings come back than were drawn (a rater unavailable, a case dropped on
verification), the run reports the shortfall against the drawn sample, not a silently
smaller stated sample; a clause's `n` in the summary counts rated cases only. A week with no
sampled reports seals no summary (the schema needs a judge pin and a clause). The record names
`human-rating/v1` and `human_report` are AAC's type names and stay as they are whoever rates; when
the designated rater is a model, its `rater_ref` and the report's text say so.

## What this skill never does

Show a rater the judge's verdict, rationale, or the case's stratum. Fabricate a rating
for an unsampled case, or for a sampled case nobody rated. Redraw or re-stratify a
sample after the manifest is sealed. Compute or publish an accuracy score, false-pass,
or false-fail rate under `calibration-summary/v1` — see the flag above. Decide the
disclosure or sample policy; both are read from the compiled resolved-spec and applied,
never chosen here.
