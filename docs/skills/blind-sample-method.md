# Blind sample: the method every Terms Pack report uses

One method, reused by every Terms Pack (pack). A pack names its own numbers in
`sample_policy`; everything else here is the same for every pack. The draw's ordering rule
and the blinding rules are defined in [`calibration-sampling-spec.md`](calibration-sampling-spec.md);
the records the run seals are described by
[`../skills/weekly-blind-expert/SKILL.md`](../../skills/weekly-blind-expert/SKILL.md), which runs them.
This page does not fork them. A report states which parts of this method it
followed; one that did not run a sample says so rather than leaving the line out.

## Sample size

**20 cases per report** for launch: 10 per stratum from the two judged strata, `met`
and `not_met`, which needs `sample_policy.per_stratum: 10`. `airline-support-outcomes` and
`eu-ai-act-obligations` set 3 today, and `everyday-rules` sets none (see [Not yet run](#not-yet-run)). The draw is stratified by the judge's verdict
and takes `per_stratum` from every verdict present, so `not_evaluable` and
`out_of_scope` reports are strata of their own and are drawn on top of the `met` and
`not_met` cases (see [Withheld cases](#withheld-cases) and
[Out-of-scope cases](#out-of-scope-cases)). When a stratum holds fewer than
`per_stratum` cases, every case in it is drawn and the report states the shortfall; the
gap is never filled from another stratum. A report that states k of n also states n.

## Draw

1. Fix the frame: every judged `clause-report/v1` the report covers (one that names a
   `judge_pin_digest`; a recomputed report has no judge to calibrate and is skipped, counted in
   the run's log), each verified before it counts. On a case shelf the reports covered are
   those in the case books of the covered days: a case belongs to the UTC day of its first
   source row (the earliest source time among the rows imported into its book), so a ticket
   imported weeks later belongs to the frame of the week it happened in (`judge/run_weekly.py`,
   evidencebook-skills#833). The frame is fixed when the week's `sample-manifest/v1` is sealed: a case
   judged into that week afterwards is outside that sample and its k of n; drawing again to take it
   in is a second sample, under step 3's rule for a redraw.
2. Draw per stratum by the rule in `calibration-sampling-spec.md`: order by the hex of
   `SHA-256(u32be(len(seed)) || seed || report_capsule_id)`, ties by capsule id, take
   the first `per_stratum`. The seed is the pack's `sample_policy.seed`.
3. Seal the draw as `sample-manifest/v1` (frame size, strata sizes, seed, rule, selected
   report ids) **before** anyone sees a case. A sample that is redrawn after the manifest
   is sealed is a second sample, and the report states both.

## Who grades

**Grader: the rater the user designates.** Who grades the sample, and what qualifies them,
is the user's responsibility, not this tool's: the tool records the ratings that rater submits.
The grader rates blind to the judge's verdict, and no rating is filled in from a timeout. A
`human-rating/v1` names the rater only by an opaque `rater_ref`, never a name, and carries
`rater {role, qualification, stated_by}`: the grader's role and what qualifies them for that pack
(for example, "airline support lead" or "EU AI Act counsel"), as stated and never verified, and
who stated them, `rater` or `designator`. Neither is a name, email, licence or registration number,
and no grader id is sealed. Its epistemic type is always `human_report`, which AAC defines as
asserted by a human: when the designated rater is not a person, `stated_by` is `designator` and
the report says who or what rated. `judge/run_weekly.py` refuses a new rating without the three.

A report states the role and qualification from the sealed ratings it cites and from nowhere else:
`graders` in the log of `judge/run_case_set.py` (for the weekly run alone, `raters` in the log of
`judge/run_weekly.py`). It says "as stated by the rater" or "as stated by the person who
designated this rater", never that either was verified. A rating with `rater: null` there was sealed
without a statement, and the report says there is no sealed statement for it.

The grader receives the packets directory and nothing else. A packet carries the case and
the evidence the judge had (the rule text, the disclosed facts, the criteria), never the
verdict, rationale, axis judgments, stratum or report id. In `judge/run_weekly.py` that is the
conversation, the criterion's id, its wording as the judged report sealed it (`clause_claim`) and
the ratings the grader may give it (`ratings`), and, in the directory's `materials/` folder shared by every packet, the pack's rubric, its policy
text and its booking database, copied by content, each checked against the digest the judged
reports sealed (the rubric's `judge_pin.axes_digest`, the reference files' `reference_digests`)
before the sample is sealed. A file that cannot be shown to be the one judged, including any
report judged before reports carried `reference_digests` (#850), stops the run before it seals
anything, and no packet is written. Each packet carries an opaque
`packet_id`, and the ratings file names it (`[{packet_id, rating, rated_at, rater_ref?}]`, with `rated_at` the time
the grader rated it), so a rating
binds to the one report its packet shows, even when two reports of one case were drawn. The
grader answers `met`,
`not_met` or `not_evaluable` for the one rule the packet names. When the pack turns on
`switches.out_of_scope_verdict` (all three packs on main do), the grader may also answer
`out_of_scope`, except on a criterion marked `never_out_of_scope`. `judge/run_weekly.py`
refuses an `out_of_scope` rating from a pack that leaves the switch off, or on a
`never_out_of_scope` criterion even with the switch on, and one refused rating refuses
the whole ratings file: no `human-rating/v1` is sealed, and no calibration summary or Close
is built. (The read frame, the sample manifest and the blind-packets record are already
sealed by then, and a refusal does not remove them.) In the airline pack those criteria are
`task_resolution.done_in_full` and `grounded_communication.no_invented_policy`; a grader
answers `met`, `not_met` or `not_evaluable` there.

## Withheld cases

A case is withheld when what the rule needs was not disclosed: the bundle's
`payloads_mode` is `none` with no disclosures, nothing in it was disclosed, or the
record named was missing or undisclosed (`judge/judge_bundle.py`). It is recorded
`not_evaluable` with that fixed reason, no judge is called, and it is never dropped. The
report counts withheld cases in the frame, by reason, beside the sample.

`not_evaluable` reports, withheld or answered so by the judge, are counted today the way
`judge/run_weekly.py` and `capsulectl calibration summarize` count them:

- **Drawn:** they are a stratum of their own, drawn by the same rule up to `per_stratum`,
  on top of the `met`/`not_met` cases.
- **Shown:** each drawn one gets a packet, so the grader sees it.
- **Counted:** each is in the drawn n and, when it is not rated, in the shortfall. It is
  in neither the k nor the n of the k of n, whatever the grader answers
  ([What the report states](#what-the-report-states)).

## Out-of-scope cases

With `switches.out_of_scope_verdict` on, the judge can answer `out_of_scope`, and those
reports are drawn like any other verdict:

- **Stratified:** the draw stratifies by verdict, so `out_of_scope` reports are a stratum
  of their own, drawn by the same rule up to `per_stratum` (3 today in `airline-support-outcomes` and
  `eu-ai-act-obligations`, 10 at launch; `everyday-rules` sets none). They
  are never taken from the `met`/`not_met` cases; they are drawn on top of them.
- **Counted:** each drawn `out_of_scope` case is in the drawn n and, when it is not
  rated, in the shortfall. Like `not_evaluable`, it is in neither the k nor the n,
  whether the verdict or the grader's answer is `out_of_scope`.

## What the report states

Agreement as **k of n** per judge pin, which the sealed summary breaks down by clause. n counts
the pin's pairs of one report and its rating where the verdict and the rating are each `met` or
`not_met`, and k those where they are the same (the rule is `capsulectl calibration summarize`'s, capsule-cli `judge/judge.go`; the run sends it every drawn report and rating and counts the left-out pairs in its log).
Beside it, the drawn n, any stratum short of `per_stratum`, any drawn case not rated (the run
log's `shortfall`), the reasons, the manifest's capsule id, and the grader's role and
qualification as [Who grades](#who-grades) says.
Never a score, a rate presented as accuracy, or a rating of the agent.

## Not yet run

Run so far for `eu-ai-act-obligations`: the weekly check of week 2025-W23, on 2026-12-11, at 3 per
stratum, 11 reports drawn from 5 conversations. The rater was a model the maintainers designated
(a Codex session), not a person, so no person reviewed it:
[result](blind-checks/eu-ai-act-obligations-2025-W23.md). That run did not use the 20-case
method. Still open:

- `judge/run_weekly.py` draws per week. A report covering more than one week draws the
  20 over the whole report period; the script has no period argument yet.
- `run_weekly.py`'s packet is the airline shape (`PACKET_FIELDS`). A pack judged from
  disclosed facts (`everyday-rules`, through `judge/judge_bundle.py`) needs a packet
  built from its bundle's disclosed records.
- `airline-support-outcomes` and `eu-ai-act-obligations` set `sample_policy.per_stratum: 3`;
  `everyday-rules` sets none (below). The 20-case method needs 10
  per stratum. Raising it is a separate pack change, because it moves the judge pin.
- `everyday-rules`' compiled `sample_policy` is `{}`, so `run_weekly.py` stops with a
  `KeyError` on that pack rather than a clean refusal.
- The 20 is meant to be `met` and `not_met` only. Today `not_evaluable` reports are drawn
  and shown as [Withheld cases](#withheld-cases) says, though k of n leaves them out.
- A pack whose `disclosure.suppress` names anything (it withholds `agent_input` or
  `agent_output` from disclosures) has no blind packets: `run_weekly.py` refuses it before the
  sample is sealed, since a blind check needs the whole case and the rule. Such a pack's weeks
  have no blind check until its `disclosure.suppress` is empty.
- The run copies every reference file the pack names into the packets directory. Every pack's
  are the public tau2 `examples/airline-data/` today. Do not run the weekly skill on a pack whose reference
  file is not public (customer or personal data) until the maintainers set a rule for that case.
