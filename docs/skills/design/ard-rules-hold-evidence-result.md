# Design note: the ARD rules hold, reported as an Evidence Result through the one gate

Status: converged (Codex and Sherlock2), round 5 plus the follow-up links. Codex's plan review (round 0) and rounds 1 to 3, and the first review by Sherlock2 and its twin, are
folded in. Issue: [evidencebook-skills#943](https://github.com/action-state-group/evidencebook-skills/issues/943), step 1
(design) of the ARD end state epic [#820](https://github.com/action-state-group/evidencebook-skills/issues/820). This
note's PR has no code.

**The bar.** The register row `rules hold | Evidence Result via the one gate`, filed on Sherlock2's review of the epic
plan (buzz://message?channel=0d760ea3-529d-4dec-b309-24184967f8e0&id=1414d1719324a3ce7c61c79bf651c6408185f9e35f6b5035d4212e55564ebb22, thread 3a9f282d, as quoted on #943).
Latest Steven ruling on this row: none yet. The nearest ruling, which this note follows, is ops `spec` u549 (2026-11-01):
a referee "recomputes the pinned Terms Pack (everyday/seller, by digest) ... and seals an Evidence Result
(met/not_met/not_evaluable per rule)". When this note is done, the path to the row is designed and split into owned
issues (section 7). The row stays Missing until those issues land.

Sources read, at these commits: evidencebook-skills 88034d6, evidencebook b610bef, capsule-cli 9acb91c,
agent-action-capsule 07efd78, capsule-engine 38b1dc8. Every file:line below is at these commits.

## 1. Two checks, kept apart

A rules hold today is one thing: the pre-action check. This row asks for a second thing, an Evidence Result. The two
answer different questions.

| | Pre-action check | Evidence Result |
|---|---|---|
| Question | May this payment go ahead now, or must the person say yes first? | For each rule of the pinned pack, was it met for this payment, and on what evidence? |
| When | Before anything is sent or paid | After the check's verdict record is sealed |
| Answer | `pass`, `pause` or `deny` on the check; `allow`, `refuse` or `ask_human` under the check-plugin contract | One claim per rule: sufficiency and verdict (`met`, `not_met`, `not_evaluable`) |
| Who acts on it | The demo, which asks the person, and capsulectl, which refuses a send without a yes | Nobody acts on it. A reader (a report, a page) shows it |
| Gate | capsulectl's deal check (`deal check`, and the recheck at send) | The Evidence Result gate (section 2) |

The pre-action check stays as it is. This note changes nothing a person sees or does before paying. Today it runs like
this:

1. The demo calls `deal check` for the payment (`examples/ard/buyer.py:386-392`, `check_payment`).
2. capsulectl runs the profile's pinned rules checker, capsule-engine `guard check` with the person's limits
   (`examples/ard/limits.py:145-162`, `pin`), from `deal check` (evidencebook `capsulectl/internal/deal/deal.go:2392`,
   `runRulesChecker`).
3. The checker prints `external-check-result/v0`. It gives one finding per rule, and one per caps period for the
   spending-limit rule (capsule-engine `go/cmd/capsule-engine/guard_check.go:350`, `externalResultOf`, and `:376`,
   `capsFindings`).
4. capsulectl seals what the rules said in the check's `verdict` record (section 3), and pauses the check when a finding
   asks.
5. The demo reads the hold from the check's output (`examples/ard/limits.py:217`, `read`) and shows the held-order dialog
   (`examples/ard/buyer.py:416-425`, `question`). The person's answer, yes or no, is sealed as an `approval` record by `deal note --kind approval`
   (`examples/ard/party.py:424-427`, called at `examples/ard/buyer.py:583, 587`).

The two checks join at the check's sealed records: the `verdict` record in the deal's journal, and a new `rules_check_input`
record holding the exact input the checker read (section 3). The pre-action check writes both, and the Evidence Result
cites both. Nothing else crosses between them. The Result never changes what the check decided, and no failure of the
Result changes the check or the payment (section 4).

## 2. The one gate

The gate is agent-action-capsule's Evidence Result validator, `go/evidenceresult`: the schema and the cross-element
rules of `spec/evidence-result-v0.md`, the same rules as the Python reference. It has two entry points over one check:
`Check` (`go/evidenceresult/result.go:218`) and `CheckRecords` (`:228`). capsule-cli adopted it and deleted its own copy
in capsule-cli#473. capsulectl verbs enter it through `cli.CheckResult` (capsule-cli `cli/result.go:76`), which calls
`CheckRecords` and adds only the `--contract` match.

| Side | File:line | What it does |
|---|---|---|
| Producer, deal plugin | evidencebook `capsulectl/internal/deal/deal_terms_seal.go:186` | `deal terms-result` checks its Result with `cli.CheckResult` |
| Producer, seal | evidencebook `result_seal.go:95` (`Book.SealResult`), called at `deal_terms_seal.go:194` | Seals the checked terms Result as one `evidence_result` record on the deal's results book `deal/<id>/results` (`deal_books.go:306`) |
| Producer, book plugin | evidencebook `capsulectl/internal/book/resultschema.go:103`, sealed at `resultbuild.go:713` | `book result build`: the same gate and the same seal |
| Producer, engine over a book | evidencebook `agentact/agentact.go:157-170` | `agentact.EvaluatePack` checks with `evidenceresult.Check`, then `Book.SealResultOnce` (`result_seal.go:25`) |
| Reader | evidencebook `report/report.go:428` | The report runs `cli.CheckResult` again on a bundle's root Result before it renders anything |

**What the gate does not check.** For a plain requirement claim, the gate checks the document: its shape, the
sufficiency and verdict pairing, the buckets and the coverage counts. It reads cited records only for `close` and
`calibration` claims. A well-formed claim with an invented digest, or with the wrong outcome for a rule, passes it. So
the producer admits a claim before it calls the gate (section 4), and the reader resolves every cited digest before it
counts a claim as supported (evidencebook `report/report.go:897-903`, `unsupportedClaims`, which a viewer renders as
`unsupported`, never met).

The rules hold's Result takes the deal plugin's path: the producer's admission (section 4), then `cli.CheckResult`, then
`Book.SealResultOnce` (`result_seal.go:25`), on a book of its own, `deal/<id>/rules` (section 4, where it is sealed). It
adds no new gate and no new seal path.

## 3. Which recorded fact backs which requirement

The contract text (agent-action-capsule `spec/evidence-result-v0.md`):

> A claim is one requirement of one contract version, evaluated once. (line 48, the 2026-09-22 ruling, quoted there
> verbatim)

> A claim MUST cite exactly one requirement (`requirement_ref`) of exactly one contract version (`contract_ref`, the
> compact `<contract_id>@<version>` reference ...). (line 66)

> A claim never re-derives, and never self-declares, its own sufficiency — "the evidence record never self-declares that
> it satisfies a requirement; the Evidence Contract defines sufficiency." (lines 125-126)

And the tier a claim states (agent-action-capsule `spec/evidence-plan-ir-v0.md:158`, mirrored by the Result's `tier`):

> `recomputed` | The result is mechanically reproducible: a deterministic function of the node's cited inputs, with no
> model inference or human judgment in the loop.

**The contract.** The pinned pack the check ran, read from the verdict record's rules block (`ruleset_id`,
`definition_digest`), never a version this note assumes. The ARD pins no pack, so `guard check` runs its buyer default,
`asg/everyday/0.3.10` today (`guard_check.go:288-291`). `contract_ref` is that id written by the rule
`agentact.packContractRef` already applies (`agentact/agentact.go:191`): the last `/` becomes `@`, so
`asg/everyday@0.3.10`. The pack is the Evidence Contract here, as it is for `EvaluatePack` and for u549's referee.

**The requirement.** A rule of that pack, one `obligations[].id` of the pack source (for 0.3.10, capsule-engine
`go/packs/everyday-0.3.10/pack-source.yaml:84-319`, `r01-research-and-prepare` to `r25-no-bypassing-safeguards`). The
checker's finding ids are the rule ids, except for the spending-limit rule, whose findings are
`r05-spending-limits#per_purchase` and `r05-spending-limits#7d` (`guard_check.go:405-415`): two comparisons of one rule,
so one requirement. The claim for each rule is the engine's rule-level verdict (`guard.RuleResult.Verdict`). For
`r05-spending-limits` that verdict is, in this order (capsule-engine `go/guard/checks.go:438-452`):

1. Any configured period failed: `not_met`, even when the other period could not be evaluated.
2. Otherwise, any configured period not evaluable: `not_evaluable`.
3. Otherwise, every configured period passed: `met`.

A period is configured unless the invocation leaves it unchecked (`--unchecked-caps`, `examples/ard/limits.py:162`); an
unchecked period has no finding (`guard_check.go:383-387`) and plays no part in the claim. Which periods were configured
is read from the check's recorded invocation (below), never from the profile's pin at a later time.

**Coverage.** A rule that does not apply to the action is no claim and counts in
`aggregate.coverage.excluded_not_applicable`, as in `EvaluatePack` (`agentact/agentact.go:284-298`). The Result also
carries `aggregate.coverage.requirements_covered` (`spec/evidence-result-v0.md:226-240`), listing every rule with a
claim or an exclusion, so a rule of the pack that the run did not report reads as not run, never as met. Rows the engine
reports that are no rule of the pack (its reference check) are neither, as in `EvaluatePack`
(`agentact/agentact.go:252-256, 274-277`).

**The recorded facts.** Two sealed records, both written by `deal check` before the person is asked anything. The
Result itself is built later, by a separate verb (section 4).

1. **`rules_check_input`, new, on the deal's private rules book `deal/<id>/rules`.** It holds the exact bytes of the
   `external-check-input/v0` document the checker read on stdin (the record and the history `rulesInput` built,
   evidencebook `capsulectl/internal/deal/rules_checker.go:617-682`), the invocation's effective arguments after the
   executable, and the bytes of each file those arguments name, which for capsule-engine `guard check` is the
   `--limits` profile (`guard_check.go:181-196`). Today the arguments are passed through unchanged and the checker
   opens the limits path itself (`rules_checker.go:198-215`), and the demo rewrites that file when the person changes a
   limit (`examples/ard/limits.py:154-162`). So the follow-up has the deal plugin parse the supported invocation first
   (section 4, admission), then read each named file once and hand the checker a private copy, as it already does for
   the executable (`privateExecutableCopy`, `rules_checker.go:251`). The bytes recorded are then the bytes the checker
   read. The record captures the run whose findings are sealed: with `--history`, that is the run given the
   counterparty's History, not the second run without it that only decides `alone_deny`
   (`rules_received_history.go:303-314`). It also holds a fresh random nonce, as journal records do (evidencebook
   `dealprofile/x-deal-v1/PROFILE.md` section 5), because its digest is carried in the verdict and an owner's bundle,
   and its content (limits, History) could otherwise be guessed and checked against that digest. It is a record type
   of evidencebook's deal plugin, and its format is specified in evidencebook (beside the deal book's record types)
   before it ships.
2. **The `verdict` record in the deal's journal**, whose rules block holds what the checker answered: `ruleset_id`,
   `definition_digest`, `checker_sha256`, and per finding its `id`, `verdict`, `disposition`, `limit` and `value`
   (evidencebook `capsulectl/internal/deal/deal_profile.go:1162`, `rulesBody` at `:420-470`; on x-deal-v1, `v1Record`
   takes the journal body from the same builder, `deal_v1_events.go:242-286`). The verdict also binds the input
   record, by a new x-deal-v1 member `rules_input` holding that record's digest. The v0 `body_verdict` is closed and
   checked against the v0 schema (evidencebook `dealprofile/xdealv1/check.go:480-483`), so the member sits beside it in
   the v1 record, as `received_history` already does (`deal_v1_events.go:290-294`), and goes through the x-deal-v1
   typed decoder and validator. A verdict is a journal record, never in a copy of the deal (`PROFILE.md:346-347`), so
   the member is disclosed to no one. It still changes the closed x-deal-v1 format (`PROFILE.md:34`), and a reader
   that predates a verdict member refuses a verdict that carries it (`PROFILE.md:347-349`): the readers at risk are the
   holder's own older tools and the Rust and Python ports. So the member is specified in `PROFILE.md` beside
   `received_history` (`:335-349`), with its schema and a fixture, and read by Go, Rust and Python from one release
   under the scoped port exception `received_history` has (`docs/PORT-PARITY.md:19-24`), before any writer emits it.

| Recorded fact | Backs |
|---|---|
| input record: input bytes, arguments, named files | the claim's inputs: the pack is replayed over exactly these (section 4) |
| verdict: `ruleset_id`, `definition_digest` | `contract_ref`, and which pack is loaded for the replay |
| verdict: `findings[]` as sealed (`id`, `check`, `verdict`, `disposition`, `limit`, `value`) | nothing on the claim directly: the replay must reproduce them, in order, or no Result is sealed |
| the check's `pause`, and each finding's `disposition` | nothing on the claim: what the result did to the action, the pre-action check's business |
| verdict: `checker_sha256`, the checker's reported `tier` | nothing: the claim's tier is `recomputed` because the producer recomputed it from cited inputs, not because the checker said so |
| verdict: `rules_input` | the join: this verdict was answered over that input |

The mapping from a rule's verdict to a claim is the one `EvaluatePack` uses (`agentact/agentact.go:284-298`): pass is
`SATISFIED`/`met`, fail is `SATISFIED`/`not_met`, not evaluable is `INSUFFICIENT`/`not_evaluable`.

**Evidence.** Each claim's `evidence[]` holds two digests, from two namespaces, which producer and reader must use
the same way:

- the input record, by its record id on the rules book `deal/<id>/rules` (a book record id);
- the verdict, by its x-deal-v1 digest: the payload commitment of the enclosing journal record, which is the key the
  journal reads x-deal-v1 records by (evidencebook `deal/journal.go:55-78`). It is not the enclosing journal record's
  id, and never the local event id x-deal-v1 uses to chain a verdict to its check (`v1EventID`,
  `deal_v1_events.go:123-128`), a hash of the deal id and a sequence number.

The claim is a
deterministic function of the input record, which a bundle of the rules book carries, so an owner can replay it. The
verdict record ties the claim to the pre-action check that held the order. `grade` is `self-attested`, as for every
Result the deal and agentact producers seal today.

**What is not a claim.**

- The held-order dialog (`screens.hold_question`, `examples/ard/screens.py:564-588`) and the card: text a person was shown.
  The record holds only a commitment to the card (`card_commitment`).
- The person's answer, the `approval` record (`deal_profile.go:1214-1232`: `choice`, `proceed`, `approver`, and a
  commitment to what was said). No rule of the pack is "the person said yes", so it answers no requirement. The Result
  neither cites it nor shows it.
- The check's own verdict (`pause`) and the check-plugin answer (`allow`, `refuse`, `ask_human`,
  capsule-emit#536): the pre-action decision. The check-plugin answer carries only reason codes such as
  `rules_escalate` (evidencebook `capsulectl/internal/deal/check_plugin.go:300-309`), never finding ids, so it cannot
  back a requirement claim.

## 4. Who produces the claim, and when it is refused

**Two steps, so the check never waits for the Result.** `deal check` (and the x-deal-v1 check, `deal_v1_check.go`) adds
only what the join needs. It parses the invocation, seals the input record, runs the checker on those bytes and seals
the verdict with `rules_input`. That is one append more than today, and it must come before the checker runs, because
the verdict binds it. The Result is built and sealed by a separate owner verb, `deal rules-result --deal <id> --check
<check id>`, beside `deal terms-result`. `--check` takes the same check id `deal note` and `deal settle` take
(`examples/ard/party.py:426, 434`), and the verb resolves it to the verdict and its x-deal-v1 payload commitment from the
owner's own records, so a caller needs no other digest. Nothing on the payment path waits for it, holds its lock or retries it:
the check's response, the approval, the send and the cancellation are as they are today.

The verb works on any verdict in the owner's journal, with or without an agreement: a hold declined before the offer was
sent, after `deal offer cancel`, included. Running it again is the retry. It first looks for a Result on the rules book
already linked to that verdict's input record and returns it, cutting a checkpoint if none covers it yet
(`result_seal.go:81-120`). Only if none is found does it replay and seal, with `Book.SealResultOnce`, whose report lock
serializes two runs (`result_seal.go:12-25`). So a retry never replays over a Result already sealed, even if the
projector changed between attempts. The demo calls the verb once, after the payment or the cancellation has completed, so even
its own process never holds the party lock or the deal store's writer lock (`examples/ard/party.py:232-234`; evidencebook
`capsulectl/internal/deal/deal_shelf.go:64-117`) while the payment path runs. Whatever the verb reports changes nothing
the person sees (section 7, item 4).

Every evaluated check can get one Result, held or not. A Result for holds alone would add a branch and report the same
claims, and it would tie this row to the open question of which pauses count as holds
([#904](https://github.com/action-state-group/evidencebook-skills/issues/904)).

**Where the code goes.** How `guard check` turns an input into findings belongs to capsule-engine, and today it lives in
its `main` package (`go/cmd/capsule-engine/guard_check.go:102-176`):

- the engine's setup: limits, unchecked periods, `WithoutApprovalRecords`;
- `ReportUnevaluable` or `CheckWithHistory`;
- the projection to `external-check-result/v0` (`:350-425`);
- removing the caps findings when both periods are unchecked.

A replay must run exactly that, so the follow-up moves it into an importable capsule-engine package that the command
and any replayer call (section 7, item 1). It is not copied. The replay and the projection to claims go in evidencebook
`agentact`, beside `evaluateActs`. They call capsule-engine's function, share one verdict-to-claim mapping with
`evaluateActs`, and reuse `packContractRef`. That keeps one place where the engine's packs meet a book (the `agentact`
package comment, evidencebook#1282). They do not call `EvaluatePack`, which reruns the engine over a book's `agent_act`
records and seals its own Result. The deal plugin keeps the input record, the verb and its admission. It already
requires evidencebook (`capsulectl/go.mod:11`).

Two capsule-engine precedents exist and are not reused, because neither takes a deal's pre-action input:

- `claim_from_guard_constraint` (`python/capsule_engine/report/result_from_folds.py:237-271`) projects the constraint
  records of a sealed guard decision capsule.
- The referee of u549 recomputes a pack over both parties' records for a dispute.

**Admission (before the gate).** `deal rules-result`:

1. Resolves the check id to the verdict in the owner's journal and its x-deal-v1 payload commitment, and reads the
   input record its `rules_input` names from the rules book. It verifies both, and checks that both belong to the deal.
2. Requires the recorded invocation to be capsule-engine `guard check` with no flags but `--pack`, `--limits` and
   `--unchecked-caps` (`guard_check.go:105-107`). `deal check` parses this before it copies any file; any other pin
   gets an input record of its stdin and arguments alone, and no Result.
3. Loads the pack by `ruleset_id` from capsule-engine's embedded list (`go/pack/registry_gen.go:94`, `pack.Embedded`,
   the list `guard check` itself picks from at `guard_check.go:330-336`), and requires its `DefinitionDigest` to equal
   the verdict's `definition_digest`.
4. Replays capsule-engine's function over the input record. It requires the replay's findings, reduced to the members
   the verdict seals, to equal the verdict's findings: the same order, the same duplicates and the same absent members.
   The members are `id`, `check`, `verdict`, `disposition`, `limit` and `value`. `rulesBody` drops the checker's
   `reason` (`deal_profile.go:420-455`), so `reason` is not compared.
5. Builds the Result from the replay, with `generated_at` set to the verdict record's committed time.

It then calls `cli.CheckResult` on the Result and seals it with `Book.SealResultOnce` on `deal/<id>/rules`, linked to the
input record.

**When nothing is produced.**

- The rules block is not `evaluated` (no checker configured, or the checker did not answer). No requirement was
  evaluated, and the block already records the cause.
- The run was evaluated, but no rule of the pack applies to the action: the Result schema needs at least one claim
  (agent-action-capsule `schemas/evidence-result-v0.json:549-552`).
- The verdict has no `rules_input`. That covers every check made before the follow-up, and a check whose input record
  failed to seal.

These are not errors: the verb says which case it is.

**When the producer refuses.** Any admission step fails, or `cli.CheckResult` refuses the document. A failure of
`cli.CheckResult` is a producer bug.

**Where it is sealed.** On `deal/<id>/rules`, a book of its own, with the input records. It is not sealed on
`deal/<id>/results`. That book holds `deal terms-result`'s Results, and `deal list` (`deal_list_reconcile.go:38-82`),
the History reader (`deal_standard_history.go:589-605`) and the terms share (`deal_terms_seal.go:369-424`) all read
every `evidence_result` there as a terms Result. `SealResultOnce` keeps the Result in the record header
(`result_seal.go:99-103`), and the input record holds the buyer's history and limits. So the rules book is never part of a copy of the deal, no share verb reads it, and only the owner's own report
bundles it. Showing it to anyone else would be a new disclosure and needs its own ruling. A deal with several checks has
several Results on that book. The owner's bundle of one Result selects that Result and its linked input record, and
withholds the headers of the other Results even where their records are carried for the interval proof (a native book
bundle withholds unselected headers, evidencebook `bundle.go:338-386`). The root gate refuses a second disclosed
Result (agent-action-capsule `go/evidenceresult/root.go:308-350`), so this is what lets an earlier Result open alone.

**Failures never change the check or the payment.**

- **A failed parse, read or copy before the checker runs** (an unsupported pin, a missing or unreadable named file, a
  failed copy). The checker runs exactly as today, with the original arguments, and the verdict is sealed without
  `rules_input`. No input record is sealed.
- **A failed seal of the input record.** The checker still runs on the same bytes, and the verdict is sealed without
  `rules_input`. That verdict is an ordinary, usable verdict, and the check has no Result.
- **A refusal or a failed seal in `deal rules-result`.** It touches nothing the payment reads. The verb reports it,
  and running the verb again retries.

## 5. Existing issues this note relies on

- [#941](https://github.com/action-state-group/evidencebook-skills/issues/941) moves the rules check to `capsulectl
  actionstate check`. Its successor path must keep the checker's findings sealed per rule, and keep the input record and
  `rules_input`, so the Result can cite them. A path that seals only an `allow`, `refuse` or `ask_human` answer is
  enough for the pre-action check and not enough for this row. This was posted on #941 as an acceptance line, not filed
  as a new issue.
- [#266](https://github.com/action-state-group/evidencebook-skills/issues/266) (x-deal-v0 acceptance) seals a declined
  hold or a deny in the deal and shows it on the receipt with nothing paid. This row neither depends on it nor changes
  it.
- [#904](https://github.com/action-state-group/evidencebook-skills/issues/904) decides whether a pause caused only by a
  rule that could not be checked is shown as a hold. The Result reports every evaluated check, so it does not depend on
  that decision.
- [capsule-emit#536](https://github.com/action-state-group/capsule-emit/issues/536) (closed) is the check-plugin
  contract and its recorded answer: the pre-action side only.
- [capsule-cli#473](https://github.com/action-state-group/capsule-cli/issues/473) (closed) is the gate's adoption.

## 6. What already exists, and is reused

| Need | Exists | Source |
|---|---|---|
| The gate | `evidenceresult.Check` and `CheckRecords`, entered by `cli.CheckResult` | agent-action-capsule `go/evidenceresult/result.go:218,228`; capsule-cli `cli/result.go:76` |
| The seal | `Book.SealResultOnce` | evidencebook `result_seal.go:25` |
| Rule verdict to claim | `agentact.evaluateActs`'s mapping | evidencebook `agentact/agentact.go:284-298` |
| Pack id to `contract_ref` | `agentact.packContractRef` | evidencebook `agentact/agentact.go:191` |
| The pack by id and digest, and its engine | `pack.Embedded`, `guard.NewEngine` | capsule-engine `go/pack/registry_gen.go:94`; evidencebook `agentact/agentact.go:145` |
| A private copy of what the checker runs | `privateExecutableCopy` | evidencebook `rules_checker.go:251` |
| An owner verb that seals a deal's Result | `deal terms-result` | evidencebook `capsulectl/internal/deal/deal_terms_result.go` |
| A v1-only member beside the frozen v0 verdict body | `received_history` | evidencebook `deal_v1_events.go:290-294` |
| A reader that checks before it renders | `report` and its `unsupported` count | evidencebook `report/report.go:428, 897-903` |

## 7. Follow-up issues

Each issue is a sub-issue of #820 and linked from #943. Each carries its Files, its acceptance, and the real hold it is
accepted on: the ARD buyer with a per-order limit below the chosen seller's price, so the x-deal-v1 `deal check` pauses
on `r05-spending-limits#per_purchase`.

1. **capsule-engine: `guard check`'s evaluation as an importable function.** The engine setup, the report and the
   projection to `external-check-result/v0` (`go/cmd/capsule-engine/guard_check.go:102-176, 350-425`) move into a
   package. The command calls it, with byte-identical output on the existing tests and vectors. Filed as [capsule-engine#360](https://github.com/action-state-group/capsule-engine/issues/360).
2. **evidencebook: the rules check's input record, and `deal rules-result`.** It covers sections 3 and 4:
   - parsing the supported invocation, and private copies of the named files;
   - the input record and the rules book;
   - `rules_input` through the x-deal-v1 decoder and validator, with a `PROFILE.md` amendment beside
     `received_history`, its schema and a fixture, and the Go, Rust and Python read of it in one release under the
     `docs/PORT-PARITY.md` scoped exception, before any writer emits it;
   - the `rules_check_input` record format, specified in evidencebook;
   - a failed parse, read or copy that runs the checker exactly as today;
   - the replay and projection in `agentact` over item 1's function;
   - the verb, its admission, its look-up-first retry and the seal.
   Depends on item 1. Filed as [evidencebook#1379](https://github.com/action-state-group/evidencebook/issues/1379).
3. **evidencebook: the owner's report resolves a rules claim's evidence across the rules book and the deal's journal.**
   The input record resolves in the rules book's bundle. The verdict is in the deal's journal, which `unsupportedClaims`
   (`report/report.go:897-903`) cannot see from that bundle. The x-deal-v1 report also refuses a deal with no agreement
   (`capsulectl/internal/deal/deal_v1_report.go:173-182`), which is the case for a hold declined before the offer was
   sent. The reader opens the owner's journal itself. It resolves the verdict by its payload commitment, verifies the
   enclosing journal record, and checks the same deal and the same `rules_input`, with or without an agreement. A digest
   it cannot resolve stays `unsupported`. Depends on item 2. Filed as [evidencebook#1380](https://github.com/action-state-group/evidencebook/issues/1380).
4. **evidencebook-skills: the ARD buyer calls `deal rules-result` after the payment or the cancellation.** One call
   with the check's `check_id`, once the payment (`examples/ard/buyer.py:591-601`) or the cancellation (`:584`, and `:589` on an error) has
   completed. Whatever it reports changes nothing the person sees. Depends on item 2. Filed as [evidencebook-skills#971](https://github.com/action-state-group/evidencebook-skills/issues/971).

## 8. Questions for Sherlock2, and its answers

1. **Door confirmation.** The follow-ups add:
   - one private book per deal (`deal/<id>/rules`), holding a new record type, `rules_check_input`, with the checker's
     exact input, and one `evidence_result` per evaluated check;
   - one x-deal-v1 member on the verdict, `rules_input`, a digest;
   - one expert owner verb, `deal rules-result`, beside `deal terms-result`.
   The book is never in a copy of the deal, and no share verb reads it. Do they carry no product meaning, and do they
   stay inside the neutrality boundary?

   Sherlock2: yes, on condition that item 2 carries the `PROFILE.md` amendment and the three-port read with a fixture
   (buzz://message?channel=0d760ea3-529d-4dec-b309-24184967f8e0&id=7a31bd37b6595de99f2d8177f8e569ffcdc8e8e43124f76bcaa1c04bdc3b8081).
   Item 2 now carries both (section 3, the verdict; section 7, item 2). Its reason, that the verdict travels in every
   copy of the deal, is not taken: a verdict is a journal record, in no copy (`PROFILE.md:346-347`). The readers the
   condition protects are the holder's own older tools and the other ports.
2. **What.** No page shows the hold's Result in this row. The demo's receipt page shows no approval (Sherlock2's PM
   comment on evidencebook-skills#927, option A), and a page that shows the hold is a later what question. Agreed?

   Sherlock2: agreed. The row stays Missing until items 1 to 4 land.
