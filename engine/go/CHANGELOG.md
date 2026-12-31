# Changelog: the Go guard module

Each entry's pack and definition lists come from the diff of `packs/*/PROVENANCE.json`
and `portedDefinitions` (`guard/engine.go`).

## Unreleased

## 0.53.0 — 2026-12-31

Pack list: `asg/everyday/0.4.1` added. Definition list: `caps/5.2.0` and `dedupe/1.2.0` added.

- Added (actionstate#4392): `guard.Constraint.Blocking()`, the `blocking` value of the constraint record: `false` for a record-only check, `true` for every other, whatever its result.

- `asg/everyday/0.4.1`. Rule 5 asks above 200 USD per purchase and above 500 USD over seven days (`caps/5.2.0`; 0.4.0 asks above 25 and 100).
- A payment of an amount the agreed offer lists twice or more is always asked about (`dedupe/1.2.0`).
- A deal or profile pinned to `asg/everyday/0.4.0` keeps its limits and behavior until it takes 0.4.1; a check that names no pack runs 0.4.1.
- With both spending limits switched off, an act that states no amount is no longer held over the spending rule.

## 0.52.1 — 2026-12-30

Pack list and definition list: unchanged since 0.50.1. The programs of the company release 0.52.0 were built with 0.50.1; this version is the first tag for programs to take with the changes below.

### Changed (capsule-engine, Go): it says which program it is, and where a Python command is

The Go program keeps the name `capsule-engine`; the Python one is now `capsule-engine-py`. `--version` prints `capsule-engine <version> (Go)`. Asked for `init`, `constraints`, `tenant`, `telemetry`, `packs`, `verify`, `bundle`, `referee`, `guard dry-run` or `guard enforce`, which only the Python program has, it names `capsule-engine-py` (exit 2, as before). ([#3886](https://github.com/action-state-group/actionstate/issues/3886))

- Raised to agent-action-capsule v0.39.0, capsule-evidence v0.19.0 and checkpointed-local-log v0.18.0. The referee now refuses some input it accepted before. A half or a Result capsule is refused when:
  - its `decision_id` is not a string (#3892);
  - it carries a `digest_alg` member at all, `SHA-256` included: omit it, and the record is verified as SHA-256 (#3517);
  - the digest of an `agent-action-capsule` or `agent-action-capsule-reanchor` reference, `source_ref` included, under `SHA-256` or `SHA-384` is not of the stated algorithm's length;
  - a provenance time is not RFC 3339 (`source_asserted_at` may still omit the time zone), or a backfilled record claims a time rung its reference does not support;
  - its verdict is `errored` with a planned or confirmed effect.
  A Result document is also refused when it asserts a reconcile sufficiency its tallies do not give.

### Added: disclosure packs compile

- `engine/go/pack` compiles a `scope.kind: disclosure` pack source, with the bytes, refusals and definition digest of `compiler/pack_compile.py` (#4148).

### Changed

- The records of the 7-day spend total are read the same way as in the Python engine (#4276).
- A deal pack's dispute side with alternative answers has one required row, met when one whole answer is held (#3975).
- The fare-rule check notes a report shows are plain sentences. Records already sealed keep their old text (#4138).
- A deal pack is read into typed rows; compiled bytes are unchanged (#4055).

## 0.50.1 — 2026-12-28

Pack list: adds `everyday` 0.4.0 (`packs/everyday-0.4.0`). Definition list: adds `dedupe/1.1.0`, `destination_rail/1.1.0`, `counterparty_identity_change/1.2.0`, `recurring_charge/1.2.0`, `refundability/1.2.0`, `checkout_domain/1.0.0`, `task_authority/1.2.0`, `instruction_source/1.0.0`, `user_control_state/1.0.0`.

- `asg/everyday/0.4.0`. `r07`, `r19` and `r20` also check purchases.
- `r27` (`dedupe/1.1.0`) asks about a payment of the same amount and currency to the same payee within 30 days, whatever key it carries, in one task too, unless the latest such payment declared a weekly or monthly repeat that is due. The same key sent again is judged as before: asked about only when both payments name a deal and the deals differ, refused otherwise.
- `r08` (`refundability/1.2.0`) reads the stated refund terms and asks when an applying term has a cost or ends within 24 hours, when all the terms one party granted have passed, or when the terms cannot be read; it also asks about a purchase or booking created for 200.00 USD or more.
- `r26` (`task_authority/1.2.0`) also covers sending, publishing, deleting, cancelling, refunding and disclosing.
- `r24` and `r25` are measured where the host supplies the source of an instruction and the user's control state (`instruction_source/1.0.0`, `user_control_state/1.0.0`). They refuse; a source or state that is there and cannot be read is asked about.
- An unreadable host report says why it asks.

## 0.50.0 — 2026-12-28

Pack list: adds `everyday` 0.3.13 (`packs/everyday-0.3.13`). Definition list: adds `credential_pattern/1.1.0`, `recipient_role/1.2.0`, `channel_change/1.2.0`, `counterparty_identity_change/1.1.0`, `recurring_charge/1.1.0`.

- `everyday` 0.3.13 finds more written forms of a password, code, card security code or PIN, flags a declared repeating subscription, finds a changed account across kinds of action when the account is supplied, and keeps no unrecognised recipient role or channel in the record. `r22` and `r27` are renamed; rule sentences say only what each check does.
- An admission pack can require a payment by invoice with a stated term (`deal.invoice_with_term`, reading `payment.rail` and the new input member `payment.term`), in Go and Rust (actionstate#3836).
  An evaluator without it refuses an input that carries `payment.term`; in Rust, a struct literal of `Payment` now names `term`.
- `admission.EvaluateJSON` is `capsule-engine admission evaluate` as a library call: the same bytes, for a command that links the engine (actionstate#3882).
- `agent-action-capsule/go` is raised to v0.31.0 and `checkpointed-local-log/go` to v0.8.0 (actionstate#3517).

## 0.48.1 — 2026-12-27

Pack list: unchanged. Definition list: unchanged.

- Comments, the README and one error message name `capsule-engine pack compile` as the compiler of an admission pack source; the Python admission writer is deleted (actionstate#3139, #3593). No behavior change.

## 0.48.0 — 2026-12-26

Pack list: adds `everyday` 0.3.12 (`packs/everyday-0.3.12`). Definition list: adds `effort_recorded/1.0.0`.

- Rule 28 of `everyday`, served by default to a buyer: what was recorded before a purchase. It reads the checker input's new `agent_effort` member, and records only. An input without the member reads `not_applicable`, saying the tool sent no notes (actionstate#3628, #3666).
- An admission pack can check the claims a History card's holder raised, and lift a tier's transaction limit (`max_decade`) when the card's rows pass (actionstate#3586, #3600).
- A dispute readiness pack source may give a row an `answer`: rows of one reason and side sharing it are one way to answer, and none is required alone; a `return_details` row is now informational, with or without it (actionstate#3420, #3455).
- `guard/external` caches its embedded schemas and packs within a process (actionstate#3373).

## 0.47.0 — 2026-12-26

Pack list: unchanged. Definition list: unchanged.

- A deal pack source can be a dispute readiness pack (`evaluator: dispute_readiness`), and `capsule-engine pack compile` compiles it; sale packs compile to the same bytes (actionstate#3420, #3437).
- Three guard reasons no longer name the reader (actionstate#3376, #3381).

## 0.46.0 — 2026-12-24

Pack list: adds `everyday` 0.3.11 (`packs/everyday-0.3.11`). Definition list: unchanged.

- A rule with a missing fact says so, and asks only when the pack says to (actionstate#2875).
- Deal, conduct and admission packs are compiled in Go (actionstate#2937, #3139), and what YAML aliases expand to is limited (actionstate#3146).
- A `negotiation` Terms Pack scope, compiled by the same compiler and decided by `capsule-engine negotiation evaluate` (actionstate#2167).
- A `capsule-engine` command that exits 2, `pack` commands included, prints one `capsule-cli-result/v1` failure object when stdout is writable and no output has started (actionstate#3141, #3181, #3183).
- Admission reads a `standard_history/9` card with the same counts as `/8` (actionstate#3121).

## Up to 0.45.0

- Added (capsule-engine#375): `capsule-engine guard check --matched-capsule-id` and `external.WithMatchedCapsuleID()` add `matched_capsule_id` to dedupe's finding for a repeat in another deal: the earlier record's capsule id from the history sent, so the host can show that deal. The engine puts it in no reason or rule row; the host must not seal it or send it to a counterparty. Off by default, because a host whose copy of external-check-result/v0 lacks the member refuses the whole result; without it the output does not change. The vendored result schema gains the member. `external.Check` and `external.CheckRules` take trailing options; `guard.Constraint.MatchedInAnotherDeal` is new.
- Added (capsule-engine#363): `external.CheckRules(input, packID, limits, unchecked)` is `external.Check`'s one evaluation that returns, beside the same `Result`, the engine's row for each rule (`[]guard.RuleResult`): every rule of the pack by id, and for caps its limits in `Parts`. A caps row with `Parts` reads `fail` if any checked limit fails; otherwise `not_evaluable` if a checked limit could not be evaluated or no limit was checked; otherwise `pass`. "No limit was checked" is the one case where the row differs from the engine's report, which reads `pass` there; the decision does not change. The rows hold full reasons, the values read and the window's key and totals, for the owner's own process and not for another party. `external.Check` and `guard check` answer as before.
- Added (capsule-engine#360): package `go/guard/external`: `external.Check(input, packID, limits, unchecked)` is `capsule-engine guard check`'s evaluation, from one `external-check-input/v0` to an `external-check-result/v0` value, with the same schema validation and refusals. The command calls it; its output does not change. The vendored schemas move to `go/guard/external/schemas/`.

- Added (evidencebook#1715): the `deal` row source in the Go and Rust admission evaluators and their shared vectors, for the retail pack `asg/admission_retail/1.0.0`. `Inputs.Payment` (`{rail, refundable}`, each nil when not recorded) and `Inputs.BuyerLimit` (`{amount, currency}`, nil when the buyer stated none) feed `deal.within_buyer_limit` (the deal's amount at most the limit, same currency, never converted) and `deal.refundable_card` (rail `card` recorded refundable). A card row may carry `on_unread: "no_card"` (`Row.NoCardUnread`): with no card received (`Card.Received()` false) the row is recorded and lowers no tier. Under a pack with such a row the decision carries `CardReceived` and its block `card_received`; other packs' blocks keep their bytes. A tier may name no band. A deal row may not decide NO.

- Added (evidencebook#1715): an x-deal-v1 admit's `card_digest` may be null when no card was received. `AdmitRefs.NoCard` (Go) and `no_card` (Rust) write it null, and `Admit` refuses them, whatever the verdict, for a decision that does not record no card received (`ErrCardReceived`, `AdmitError::CardReceived`): one with a card, or one under a pack with no `on_unread: "no_card"` row. `capsule-engine admission evaluate --admit FILE` reads `"card_digest": null` from the file (an absent member is still refused) and prints the decision's `card_received` when the pack records it. A digest stays allowed as before.

- Added (evidencebook#1954): two card checks over a peer's published verdict counts for the last `window` closed weeks, in the Go and Rust admission evaluators and their shared vectors. `card.verdicts_corroborated` passes when a corroborated total above zero is published and is never a fail; `card.verdicts_contradicted` fails when a contradicted total above zero is published, passes when another class has a published total and every listed week's contradicted cell is suppressed `below_floor`, and is `not_read` for anything else (a `complementary` suppression and an absent cell included). Both are `not_read` unless the period policy is a week with floor 5, and the classes are never added. `Served` gains `Contradicted` (Go) and `contradicted` (Rust), filled by the caller; the `/0` reader leaves it empty. A pack sets the rows to `record`, and only an operator's `on_fail: LIMIT` makes a row decide.

- Added (evidencebook#1727, part B): the admission evaluator composes two packs on one node (`admission.Compose` in Go, `compose` in Rust, and a second `--pack` on `capsule-engine admission evaluate`). Each pack keeps its own trust roots; a shared row id that fails in either copy fails in both; the outcome is the stricter of the two (NO, then a LIMIT that does not admit the deal, then ASK, then LIMIT, then GO), the lower ceiling applying when both limit. The block names both packs, baseline first, with `composed_pack_digest`, the pack of each row and of the tier. A third pack, or a shared row that is NO in one pack and a card, judged, vouch, stake or bound row in the other, is refused when the packs are combined. One pack is unchanged in every byte. Shared vectors: `vectors/engine/admission/v0/compose.json`.

- Added (evidencebook#2196): `admission.StandardHistory7Counts` reads the ladder's inputs from a `standard_history/7` card (spec/standard-history-v0.md §16). `card.disputes_against` counts `against_final` out of the four `_final` outcomes, so a provisional ruling is never counted against the holder and never leads to a NO; `Disputes.Provisional` carries the provisional total apart. `/4` and `/6` cards stay unread.

## 0.9.0 — 2026-12-05

A minor on v0 (RELEASING.md): a new pack version (`asg/everyday/0.3.10`, `packs/everyday-0.3.10/PROVENANCE.json`), a new ported definition (`counterparty_seen_before/5.0.0`), API additions (`guard.RuleResult.Disposition`, `guard.Engine.WithUncheckedCaps`, `admission.StandardHistory5Counts`) and new command surface (`guard check --unchecked-caps`, `admission validate`, the findings' `disposition`). Cut so evidencebook-skills' ARD setup, which installs the latest `go/v*` (evidencebook-skills#909), gets findings that say ask or deny. Behaviour changes: on a history that may be missing acts, Go no longer allows a pay Python refuses (#328); `guard check` defaults a buyer to `asg/everyday/0.3.10`, where it was 0.3.8; dedupe's repeat-in-another-deal finding reads in plain words (#355). Merged since v0.8.0 that touch `go/`: #324, #326, #329, #330, #332, #334, #341, #342, #349, #356; #324, #326, #332 and #334 change only tests, CI, the README or a comment. The entries below cite issues, not PRs.

- Changed (capsule-engine#355): `capsule-engine guard check` gives dedupe's finding for a repeat in another deal the reason "the act matches one already taken in another deal recently", in plain words, where it printed the rule's first clause, "the same act was taken in another deal inside the window". capsulectl shows and seals this reason as the finding's words. The entry matches only the guard's whole reason, so a reason that quotes it (a `recipient_role` reason repeating the role given) keeps its own words. The guard's full reason, in Go, Python and Rust, and the shared vectors do not change; only the `pay-repeat-other-deal` `guard check` golden does.
- Added (capsule-engine#347): `guard.RuleResult.Disposition` and `RulePart.Disposition` (`DispositionAsk`, `DispositionDeny`), and `capsule-engine guard check` fills external-check-result/v0's `disposition` on each finding that moved the decision: what the engine did with that rule's result on its own, as the guard's decision treats it, not the pack's declared DO/ASK/NEVER (a declared ASK on `dedupe` still refuses; `counterparty_seen_before` asks whatever is declared; nothing asks on a class with no approver). Every failing finding carries one, a check that held or refused the action without failing carries one, and each caps limit carries its own. `action_class_gate` is one failure: its rules ask only when every selector it failed on asks. No verdict, reason or other finding member changes; the report goldens and `guard check` goldens gain only the member.
- Added (capsule-engine#348): `capsule-engine admission validate --pack FILE [--pack-id ID --digest SHA256]` loads an admission pack as `admission evaluate` does and prints `{"kind":"admission","pack_id":...,"definition_digest":...}`, or exits 2 with the loader's refusal. `admission evaluate` and `admission validate` now refuse a `--pack-id` or `--digest` given empty (`--pack-id=`), which `evaluate` read as no pin. Every refusal the command prints is now one line (line breaks read `; `, control characters escaped), where a pack refused for several reasons printed one per line. The refusal-vector case builder moves to `internal/refusalvec`, shared by the loader's test and the command's.

- Added (capsule-engine#331): `admission.StandardHistory5Counts` reads the ladder's inputs from a `standard_history/5` card (agent-action-capsule spec/standard-history-v0.md §14, go/v0.26.0), the one commerce card, as `StandardHistory3Counts` reads a `/3` card: its bands and received disputes, which under `/5` count shop purchases paid up front too. Each of the `/1`, `/3` and `/5` readers refuses the others' cards by derivation. The rust crate reads the same (`standard_history_5_counts`) and decides the new reader vectors `conformance-vectors/admission/v0/standard-history-5.json`. No pack, vector decision or digest changes.
- Added (capsule-engine#340): `capsule-engine guard check --unchecked-caps per_action,window` (either or both) names the caps periods the host says the person set no limit for. Such a period is not compared: the command prints no finding for it (never a `pass`) and no window-coverage `not_evaluable`. The flag is refused for a period the `--limits` file also sets for the pack being run. Library form: `guard.Engine.WithUncheckedCaps(keys...)` with `guard.CapsKeyPerAction` and `guard.CapsKeyWindow`; where the pack has that limit, the caps evidence's `limit_sources` gives that period the source `host_left_unchecked` (`guard.LimitSourceUnchecked`). Without the flag nothing changes; the policy-profile/v0 format is unchanged.
- Fixed (capsule-engine#328): the caps window now treats a history that may be missing acts the way Python does. A history declared complete but holding an act whose `item_ref` cannot be read, or a history that is absent or null, made Go evaluate the 7-day window where Python's caps reports it not evaluable, so Go could allow a pay Python never allows. The window is now not evaluable on such a history: a pay that would otherwise be allowed asks when the class has an approver and is refused otherwise. `DecodeCheckInput` no longer counts an absent or null history as complete. `guard check` refuses every one of these inputs by schema (`history` must be an array, an `item_ref` 64 hex digits), so only a library caller of `DecodeCheckInput` and `CheckWithHistory` could reach this. The shared vectors `conformance-vectors/guard/v0/item-ref-unread-vectors.json` pin both engines to Python's decision.
- Added (capsule-engine#327): pack `asg/everyday/0.3.10` (`LoadEveryday0310`, definition digest `a2859695...bc3b`) and the ported definition `counterparty_seen_before/5.0.0` (`a8dbea32...8df5`), as in the Python package: on a history that may be missing acts (`InputHistory` not complete, or an act's `item_ref` unreadable), a purchase with no earlier act counted to its payee is an in-scope `n/a` that asks (`Constraint` marks it; `Decision` lists it beside caps), not a first-time-merchant failure. The report reads r02 and r06 as `not_evaluable` with the reason; an approver-less refusal for it alone is `RefusedUnevaluated`. `capsule-engine guard check` now defaults a buyer (or no `party_role`) to `asg/everyday/0.3.10`, where it was 0.3.8, so on an incomplete history r02 and r06 read "the history of earlier purchases supplied is incomplete", as r05's 7-day limit does; a `rules_pin` naming another pack keeps it. 0.3.9 and earlier stay embedded at their digests; the shared vectors move to 0.3.10.

## 0.8.0 — 2026-11-24

A minor on v0 (RELEASING.md): an API addition (`admission.Decided`, `Disputes.Decided`, `ReasonNoDisputeTally`, `Row.RecordUnread`), a new admission predicate and pack row field, and the command's rows gaining `reason`; no `go/packs` pack version or ported definition changes since v0.7.0 (`git diff go/v0.7.0..origin/main -- go/packs go/guard/engine.go` is empty). Cut so evidencebook-skills#280's ARD demo can run `capsule-engine admission evaluate` on a seller card with a lost dispute. Merged since v0.7.0 that touch `go/`: #322.

- Added (evidencebook-skills#280): the admission predicate `card.disputes_against` (param `max`), the disputes others raised about the counterparty that were decided against it, out of those decided, read from its card; and the row field `on_unread: "record"`, allowed only on that check's `LIMIT` row with no `ask`, which records a verified card with no dispute tally (`reason: no_dispute_tally`) instead of limiting, Sherlock2's interim until evidencebook-skills#281. `Disputes` gains `Decided{Against, Of}` (nil when the caller did not read them, which reads `not_read`, never a pass); `StandardHistoryCounts` and `StandardHistory3Counts` fill it from `disputes.received.by_outcome` (`against`, and `for + against + split + no_finding`), leaving the `raised` side out (AAC standard-history-v0 §5.4). The command's `rows` carry each row's `reason`. The rust crate decides the same shared vectors (`packs/disputes-against`, `packs/disputes-against-strict`, the reader vectors and four loader refusals). No existing decision block changes.

## 0.7.0 — 2026-11-23

A minor on v0 (RELEASING.md): an API addition (`guard.Engine.WithPersonProfile`), a command flag (`guard check --limits`) and a behavior change in `go/referee`'s `VerifyResult` (#319, below); no `go/packs` pack version or ported definition changes since v0.6.0. Cut for the evidencebook-skills badges demo (evidencebook-skills#220), which runs `capsule-engine guard check` with a person's limits. Merged since v0.6.0 that touch `go/`: #319, #320.

- Added (capsule-engine#314, #320): `capsule-engine guard check --limits FILE`, where FILE is a policy-profile/v0 of limits the host says the person set. The chosen pack's caps are applied as person-set limits (`guard.LimitSourceProfile`, finding reason " you set"; a failed one escalates); rate_cap and counterparty_list go through `WithProfile`; entries for other packs are ignored. Library form: `guard.Engine.WithPersonProfile(Profile)`, which reads caps by canonical class and refuses a key or class the pack declares no default for, as Python's `resolve.py` does. The values are limits already in force: the host applies any cooling-off and decides which file is the person's activated profile. A passing result reads the same with or without `--limits`, so the host, not the result, is the record that a person's limits were checked. The result carries no profile digest, because `external-check-result/v0` is closed. This replaces the 0.6.0 note that `guard check` applies the pack's own limits only.

- Changed (capsule-engine#318): `go/referee`'s `VerifyResult` holds the Result document to AAC's Evidence Result v0 schema through `agent-action-capsule/go/evidenceresult.Check` (v0.21.0), not the older revision Python vendors; the embedded copy of that schema and the Go port of Python's cross-element checks are deleted. Newly refused: a claim with `evidence: []`, and an evidence digest with a trailing newline. Newly accepted: the AAC-only members (`applies_from`, `coverage_declaration`, the `out_of_scope` verdict and bucket) when well formed. A Result with a `close` or `calibration` claim is refused as `result_invalid`, because `VerifyResult` carries no cited records. The Python judge's sealed Results are all accepted (six lab-fault scenarios, committed as `conformance-vectors/referee/v0/judge-results.json` and decided by a Go test and by `referee_vectors.py --check`); Python's own check keeps the older revision, so the two receivers now differ on those inputs, pinned by `go_expected` on two shared referee vectors (`scripts/referee_vectors.py`, `KNOWN_GO_DIFFERENCES`).

## 0.6.0 — 2026-11-21

A minor on v0 (RELEASING.md): an API addition (package `go/referee`) and a new command (`capsule-engine guard check`); no `go/packs` pack version or ported definition changes. Cut for evidencebook#624, whose `book referee receive` verb calls `go/referee`. Merged since v0.5.0 that touch `go/`: #313, #316.

- Added (capsule-engine#315, #316): package `go/referee`, a receiving party's check of a referee's sealed Result, ported from Python `capsule_engine.referee.verify_referee_result`. `VerifyResult` checks that the Result capsule verifies, is signed by the referee key both halves' terms name, names exactly the two halves given, and is the Result document it commits to, which verifies as an Evidence Result v0 document against the schema the Python check uses (`https://agentactioncapsule.org/schemas/evidence-result-v0.json` as vendored in `python/capsule_engine/schemas/vendor/`, sha256 `cf46d273e0220a6a6e9cfa4e41b331b6a6a155d053ca81cc33f3c004dfa734a9`, embedded and held byte-equal by a test). `agent-action-capsule/go/evidenceresult` checks a later revision and decides some Results differently, so it is not used; which revision a receiver should hold is capsule-engine#318. `BindOpenings` checks that each half is authentic and each opening recomputes its half's `action_digest`, and that the halves are not signed by one key. Refusals are `*Error` with the nine Python `RefereeError` codes the receive path can raise (`half_unverified`, `opening_mismatch`, `halves_unpaired`, `result_unverified`, `not_named_referee`, `not_a_result`, `other_deal`, `result_mismatch`, `result_invalid`); input on which Python raises a non-`RefereeError` exception (a half with no `capsule_id`, a float in the Result, terms that are not an object) is `not_a_result`, as evidencebook's Goose node maps it. Both Python and Go decide `conformance-vectors/referee/v0` (`scripts/referee_vectors.py`). The `_check_half` terms and operator checks, `_check_pair`'s answer link, `_check_shared`, and sealing are not ported. Makes `agent-action-capsule/go` a direct dependency.
- Added (capsule-engine#313): `capsule-engine guard check [--pack ID]`, a deal profile's rules checker for the embedded packs: one `external-check-input/v0` in, one `external-check-result/v0` out (the guard's per-rule report as findings, caps split per limit, reasons shortened to one clause, `Asks: ` sentences kept whole). The packs and evidencebook's public input and result schemas are embedded. It applies the pack's own limits only: a limit a person sets is not applied by this command, so a host that lets a person set limits applies them itself. `guard/testdata/emit/golden/` now holds this mapping's expected bytes, asserted by a test; four goldens no test asserted are replaced (the old files read `not_evaluable` where the guard, unchanged here, decides `escalate`, and one read a raw reason where the pack's `Asks: ` sentence is kept). Adds the dependency github.com/santhosh-tekuri/jsonschema/v6 (command only). `go/guard` is unchanged.

## 0.5.0 — 2026-11-21

A minor on v0 (RELEASING.md): API additions (`Decision.Admit`, `AdmitRefs`, `Decision.AdmitsDeal`, `Inputs.Pin`, `Inputs.Streams`, `StandardHistory3Counts` and the rest below), new admission predicates and the x-deal-v1 reader; no `go/packs` pack version or ported definition changes. Cut for evidencebook-deal's `deal agree` path, whose hosts run `capsule-engine admission evaluate --admit` (capsule-engine#303). Merged since v0.4.0 that touch `go/`: #300, #302, #305, #306, #310, #311; #307 and #308 change the Python package only.

- Added (capsule-engine#303): `Decision.Admit(AdmitRefs)` writes the decision as the body of an x-deal-v1 `admit` record for the caller to seal (outcome, tier, every row that applied to the deal's tier, pack digest, and the caller's ask and answer digests, card digest and nonce), refusing a decision without a tier (`ErrNoTier`); `Decision.AdmitsDeal` is set for GO and for LIMIT at a tier that holds the deal's band. `capsule-engine admission evaluate --admit FILE` prints both, drawing the nonce from `crypto/rand`. The rust crate decides the same shared vectors (`admit.json`). No decision block changes.
- Changed (capsule-engine#309): a checked record whose deal profile cannot be read (two profile blocks, an unknown version, or a v1 block that does not name itself) is read from its capsule header alone, as the Python replay reads it, so the engine decides deny, as Python does, instead of deciding on the body it cannot trust (escalate). The four `x-deal-v1-vectors.json:inputs/v1-check-*` known differences are removed. The decision is the engine's; a caller that refuses on `Unevaluable()` is unchanged, and the report adds no deal-conflict row for it.
- Added (capsule-engine#304): the admission predicates `card.witness_label` (records the verifier's label, `witnessed`, `unwitnessed` or `unknown_witness`, on its row), `card.log_key_accepted`, `card.not_behind_pin` and `card.no_dropped_stream`, with `Inputs.Pin`, `Inputs.Streams`, `Card.LogKeyAccepted`, `Card.Checkpoints` and `Receipts.Presented`. The rust crate decides the same shared vectors (`packs/pins`). No existing decision block changes.
- Added (capsule-engine#301): the guard reads x-deal-v1 records (evidencebook v0.18.1) beside x-deal-v0. `profileBlockOf` finds the one profile block; a v1 `perform` or `settle` is read as an act step and `detail_change` as `change`; the journal and journey overlay records that keep v0's bodies (`check`, `claim`, `message` and the rest) read as their v0 namesakes. A v1 `settle` in a history counts at the amount of its capsule's `settlement` member (a payer leg is money out, a payee leg money in, `body.reverses` the act reversed). A settlement amount above 2^53-1 is unreadable (the Python replay holds the same bound). The companion-profile reader (`dealBlock`) reads either version's block, as Python's does; the sale-thread readers stay on x-deal-v0, as Python's do. Fails closed: a payer `settle` with no readable settlement member, and a history act whose record names two profile blocks, an unknown profile version, or a v1 block that does not name itself, is refused at decode; a check record in that state is marked not evaluable. `x-deal-v0` records are read as before.
- Added (capsule-engine#299): the own-settled lift (admission pack profile v0 section 4.1). Go and Rust read an optional row field `lift` `{tier, unless_fail}` on an `own.settled` row whose `on_fail` is `record` (a lifting row decides nothing itself; the loader refuses `lift` on any other row): for a deal at or below the lift tier (never above the pack's top tier) whose lifting row passes, with no `unless_fail` row failing and every card row up to that tier `not_read`, those card rows count as passed (the counterparty served no card), and the lifting row reports effect `lift`. A pack without `lift` decides as before. The shared vectors add admission-muse-buyer@1's fixtures and the lift lint refusals.
- Added (capsule-engine#298): `StandardHistory3Counts` reads the ladder's inputs from a `standard_history/3` card (agent-action-capsule spec/standard-history-v0.md §11, a107d4af). `StandardHistoryCounts` is unchanged for `/1` and refuses a `/3` card by its derivation; `/3` refuses any other token the same way.

## 0.4.0 — 2026-11-17

A minor on v0 (RELEASING.md): API additions (`StoreHistory.Log`/`Artifacts`, `CoverageAsk`, `Card.Stapled`) and a new admission predicate; no pack version or ported definition changes. Cut for the 2026-11-19 Goose ARD demo, which runs `capsule-engine admission evaluate`. Merged since v0.3.0 that touch `go/`: #281, #285, #290, #291; #283, #287, #289, #293 and #295 change the Python package or repository files only.

- Changed (capsule-engine#290): the indirect agent-action-capsule go dependency moves from v0.7.0 to v0.21.0.
- Added (capsule-engine#269): `StoreHistory.Log()` and `StoreHistory.Artifacts()` return the CLL entry log and artifact store the history reads, for read access only (they are the raw stores; an append or put through them skips the history's put-then-append order).
- Added (capsule-engine#284): `InferenceServiceHistoryCountsFor` and `CoverageAsk`, the requester's
  coverage ask for an inference-service-history/0 answer: an `expected_pin`, or a `min_freshness` by
  size (records) or by time. An anchor that does not meet the ask, and an ask that is not exactly one
  of the three, are refused as `anchor_match`. `InferenceServiceHistoryCounts` is unchanged and
  asks by pin. `Card.Controller` is documented as the caller's, already verified against a controller
  binding.

- Added (capsule-engine#277, D-31): the admission predicate `card.not_stapled`, and `Card.Stapled`, which the caller sets for a card that arrived with the holder's own message and was not asked for. The row passes for a verified card that was asked for, fails for a staple, and is not read without a verified card. A pack keeps a staple to the lowest tier with a `from: T1` LIMIT row that carries an `ask`: ASK above T0, or LIMIT at T0 when the ask budget is spent. The Rust evaluator adds `Card::stapled` the same way.

## 0.3.0 — 2026-11-02

A minor on v0 (RELEASING.md): a new pack version, new ported definitions and API changes, some
breaking (the history, `pack.yaml` and `ReadLedger` entries below). New pack version:
`asg/inference/0.1.0` (`packs.Inference010`); the other embedded packs keep their digests. New
ported definitions: `rate_cap/1.0.0` (`a2628f67...13d93`) and `counterparty_list/1.0.0`
(`d9516293...e18f65`). New command: `capsule-engine admission evaluate` (capsule-engine#278), so
evidencebook#332 can pin a go/ tag. Merged since v0.2.0: #256, #263, #264, #265, #266, #267,
#268, #273, #274, #275, #276, #279, #280.

- Added (capsule-engine#276): the node baseline pack `asg/admission_node_baseline/1.0.0`
  (vectors in `conformance-vectors/admission/v0/admission-node-baseline-1.0.0`, source in
  evidencebook-skills), and two predicates. `card.witness_receipts` (param `min`) reads the new
  `Card.Receipts`, the witness receipts the caller counted on the card's checkpoints out of the
  checkpoints. `card.referee_verdicts` (params `window`, `min_periods`) reads the new
  `Served.Verdicts`, the closed periods' `referee_verdicts` cell of one class, `corroborated`
  (dimension `{"verdict": "corroborated"}`, vector-only: ISH SH-12, SH-14), as the served periods
  row reads served totals; a period counts when that cell is published above zero, and the four
  classes are never added to one another. `InferenceServiceHistoryCounts` now fills
  `Verdicts` when the answer declares the unit; an answer that declares only that unit sets
  `VerdictsOnly`. The three counts are never added to one another, and a count the card does not
  carry is not read, so the pack's `missing` decides. Decisions on existing cards keep their bytes.
- Changed, breaking (capsule-engine#252): one pack format. Every embedded pack version now ships
  its definition as `pack-source.yaml` (`scope: {kind: live}`, `pack_version`, and the `check` each
  cited wicket implements), and no longer as `pack.yaml`: code that reads `pack.yaml` out of an
  embedded FS (`packs.Everyday038` and the rest) gets not-exist. Load a pack with `LoadFrom`,
  `LoadPath` or the `LoadXxx` functions, which read `pack-source.yaml`, or pass its bytes to the new
  `LoadSource`; `Load` refuses them. The source-only fields are not in the digest, so every pack
  keeps its digest. A directory holding both `pack-source.yaml` and `pack.yaml` is refused.
  PROVENANCE.json lists `pack-source.yaml`, with the `pack.yaml` sha256 it was converted from.
- Deprecated (capsule-engine#252): `Load` and reading a `pack.yaml` directory through `LoadFrom`
  and `LoadPath`, for packs authored outside this module; removed in v0.4.0.

- Added (capsule-engine#273): `InferenceServiceHistoryCounts` reads a Mesh node's
  `inference-service-history/0` Standard answer as `Card.Served`. The answer is the node's own
  count of the exchanges it served in each closed period. The function takes the definition
  document, the artifact, the checkpoints (time and records covered) the caller read from the
  embedded `history_card/1`, and the requester's `expected_pin`. The periods start at the first
  checkpoint that commits a record (ISH §6.3). It checks each History property it can
  compute from those bytes: `definition_form`, `definition_binding`, `artifact_form`, the coverage
  declaration, `units`, `labels`, `period_alignment`, `period_anchor`, `period_floor`, and that the
  answer's anchor is the pin (`anchor_match`). A refusal is an `*InferenceServiceHistoryError` naming the property
  that fails, so the card is `CardUnverifiable`; an unknown profile or a Detailed definition is
  refused the same way. `capsule-engine admission evaluate` (#278) reads `card.reason` and `card.served` in its input. `Card.Reason` (new) carries that property into the `card.verified` row,
  which records only a name from `InferenceServiceHistoryProperties`, never the detail.
  Also added: the predicate `card.self_reported_served_periods` (params `window`, `min_periods`). It
  counts the closed periods whose served total is published. A suppressed total, or a period the
  answer does not list, is not counted, and is never a fail on its own. The row never adds counts
  across periods or models. Its block entry carries `label: "self_reported"` and `not_counted` by
  reason. A decision on such a card records `coverage` with population `NOT_CHECKED`. Decisions on
  other cards keep their bytes. Every count stays the node's own statement, checked property by
  property; nothing here scores or ranks a node.
- Added (capsule-engine#278): the command `capsule-engine admission evaluate`, for callers that are
  not Go (the Python evidence facade, evidencebook#332), and `admission.DecodeInputs`, the JSON form
  of `Inputs` that the conformance vectors and the command share. The command reads a pack and the
  inputs as JSON and prints the decision as one JSON object, with its decision block and that
  block's SHA-256. It decides the shared vectors as `Evaluate` does. See README.
- Added (evidencebook-skills#87): `StandardHistoryCounts` reads a verified `standard_history/1`
  card's bands and received disputes as `Card.Bands` and `Card.Disputes`. A band's subjects are its
  decided deals (`held` plus `did_not_hold`), and its adverse count is `did_not_hold`; a null-decade
  band is skipped. The card's received disputes are read as `Disputes.Open` out of `Disputes.Of`.
  Also added: the predicate `card.open_disputes` (param `max`), which shows the open-dispute count
  beside the ladder and never decides NO.
- Added (capsule-engine#267, evidencebook-skills#79): the admission predicate
  `card.band_history_or_stake`, the per-band ladder. A deal passes when it is within the earned band
  plus `step_decades`, or when a stake on a pinned rail covers it. The earned band is the highest
  decade in the deal's unit with at least `k` corroborated, net-settled subjects and an adverse share
  within `max_adverse_permille`. A row that does not pass limits to the tier its earned history holds.
  `Card.Bands` (new) carries the card's per-band counts. Also added: `TrustRoots.Rails`, adapter
  declarations pinned by `{id, digest}` (AAC#406), and `Stake.Rail`.
- Changed (capsule-engine#267): `stake.covers_deal` counts a stake only on a rail the pack pins in
  `trust_roots.rails`, and any other stake is `not_read` (AAC#406, `NOT_CHECKED`). A pack compiled
  before rails pins none, so it keeps its bytes and digest, but each stake it reads is now `not_read`
  where a covering one used to pass. The change fails closed.
- Added (capsule-engine#265): the package `admission`, the admission evaluator. `Load` and
  `LoadPinned` read an admission pack's `pack-definition.json` (admission pack profile v0,
  evidencebook-skills#51, compiled there from `pack-source.yaml`): only bytes that are exactly
  the JCS of their own parse, decoded strictly. They refuse a pack that breaks the admission
  rules: NO only from platform, own-history and operator rows, a judged row only caps, a
  missing input never defaults to GO, and no field a score could ride in. `Evaluate` gives a
  `Decision` (GO, ASK, LIMIT or NO, the tier, the band, each row with its count and
  denominator, the derived asks), and `Decision.Block` is the `admission_decision` block a
  caller seals. The band `(unit, decade)` is computed exactly from the amount's digits.

- Added (capsule-engine#263): the `required_fields` check (`action_semantics_v0`). An action whose
  verb names one of the pack's action types (`pack.Pack.ActionSemantics`, new) is refused, n/a and
  fails closed, when it lacks a field that type requires. An action whose verb names none gets no
  constraint, so existing decisions keep their bytes. `Action` gains `ModelID` and `Provider`, the
  last normalized fields it did not carry; `NewEngine` refuses a pack requiring a field `Action`
  does not carry.
- Added (capsule-engine#263): the embedded pack `asg/inference/0.1.0` (`packs.Inference010`,
  `pack.LoadInference010`). It cites `rate_cap/1.0.0`, `counterparty_list/1.0.0` and
  `dedupe/1.0.0`, which are now ported. `rate_cap` compares a peer's advertised input and output
  rates (the new `Action` fields `InputMsatPerMillion` and `OutputMsatPerMillion`, in msat per
  million tokens) with two caps. A rate over its cap fails. A missing rate is n/a and fails
  closed, so the action is refused. `counterparty_list` is a deny or allow list. Its
  `disposition: ask` joins the failures that ask an approver.
- Added: `DecodeProfile`, `Profile` and `ProfilePack` read a policy-profile/v0.
  `(*Engine).WithProfile` lays the profile's `rate_cap` caps and counterparty list over the
  pack's wickets. It refuses another pack's values, a check the pack doesn't cite, a rate cap the
  wicket doesn't declare, and caps limits: callers give those through `WithOperatorLimits`.
  `ListEntry` and `ProfileFormat` are exported.

- Changed, breaking (capsule-engine#255, ledger removal step 3): the checks read earlier records
  through a `History` (`Find`, `Get`, `Size`) instead of a `[]Record` ledger. `Engine.Check`,
  `CheckWithTaskAuthority`, `CheckReplay`, `CheckWithRecords` and `CheckSale` take a `History`; a
  nil one holds no records. Each check asks for the records that can bear on it by equality on
  indexed fields (`IndexPaths`), and dedupe also by its window's start; its rule over them is
  unchanged. `MemoryHistory` holds records in memory. `NewStoreHistory` reads a CLL entry log beside
  capsule-emit's artifact store: it declares `IndexPaths` on the store's namespace and returns the
  records the log holds, in log order. A `History` read error is returned by the check, never a
  decision.
- Changed: decisions do not change, with two exceptions. Over `NewStoreHistory`, dedupe does not find a
  record whose timestamp the store cannot read as a time (more than nine fraction digits, or a comma
  before them). Over any history but a check input's (`CheckWithHistory`, which caps still reads
  whole), caps reads only the records under its fold key, as the Python engine does, so an accepted
  copy of an act under another operator or developer no longer keeps that act from counting.
- Changed, breaking: the check-input history struct `History` is renamed `InputHistory`.
- Added: `History`, `Query`, `IndexPaths` and the `Field*` constants, `MemoryHistory`,
  `NewStoreHistory` with `StoreHistory` and `StoreLog`, and `DecodeCapsule`, which reads one stored
  capsule as the checks read it.
- Removed, breaking: `ReadLedger`.
- Added: dependencies on capsule-emit's Go module and checkpointed-local-log's Go module, pinned
  to unreleased revisions until their next releases.

## 0.2.0 — 2026-10-24

A new pack version (a minor on v0, RELEASING.md): everyday 0.3.9 and seller 0.1.6, and the report's
reasons for the action_class_gate rules. The packs and definitions of 0.1.3 are unchanged beyond
the additions below.

- Changed (capsule-engine#234, ruling A on #214 hold A): under a fold that counts executed acts
  (spend.weekly/3.1.0), a check input's history lets a cancel or refund free the headroom of the
  partial charge it cites, as the Python engine does (`historyFreed`). It lowers that charge's
  counted amount by the amount it returns, never below its `spend_minor`; it must state the money
  moved in, cite the charge's capsule id under `supersedes`, carry its operator and developer,
  and be sealed between the charge and the check. Any other cancel or refund frees nothing. No
  exported API, pack or definition changes; frozen folds are unchanged.
- Changed (capsule-engine#182): `Report` words an `action_class_gate` rule's reason without a
  selector or an action-class name, as the Python reference does. Rules 11 and 12 read "Asks: first
  time sharing your {class} with {party}", filled from the role and classes `recipient_role`
  recorded; every other gate rule says "This rule does not apply to this action.", "Asks: this kind
  of action needs your approval first." or "The rules do not recognise this kind of action, so it is
  held.". Verdicts, outcomes, evidence digests and sealed reasons do not change.
- Added (capsule-engine#182): packs `asg/everyday/0.3.9` (`LoadEveryday039`, definition digest
  `acb8a0f7073b872e0a1cc367997ace49dd69fd4e63fe60996c328d8b324ac4a7`) and `asg/seller/0.1.6`
  (`LoadSeller016`, `5e112a7f5136e2193adb177605dfad10b7b0753a2de93ed72e446695b7acc56a`): wording
  only (rule 3's statement and the one platform definition in r03 and s01). Every wicket and fold is
  0.3.8's and 0.1.5's. The shared conformance vectors move to them; 0.3.8 and 0.1.5 stay embedded.

## 0.1.3 — 2026-10-23

Fixes toward the Python engine, the reference (capsule-engine#214). No exported API changes,
and the packs and definitions are those of 0.1.2. Outcomes move only where a fix below says
so.

- Fixed (group 1): when dedupe matches the same act in another deal, its evidence's
  `matched_amount_minor` is the matched history act's spend, the amount dedupe keyed it on
  (`keyAmount`), as the engine reports it. It was the act's stated `amount_minor`. Only the
  evidence digest changes.
- Fixed (group 2): a check held because the record names another action taxonomy carries the
  engine's evidence, `{constraint_id, in_scope, missing_field, taxonomy_mismatch:
  {record_taxonomy_version, engine_taxonomy_version}}`. The checks held are now the engine's:
  every check but dedupe, verify_before_dispatch, single_commitment, promise_never,
  release_on_acceptance, credential_pattern and plan_containment. So the seller packs'
  `price_floor` and `offer_expiry` are now held, and `promise_never` is no longer held: it
  runs and decides. A record at another taxonomy can change outcome: one whose only failure
  was `price_floor` or `offer_expiry` is now refused (`deny`, `RefusedTaxonomy`) where it
  failed that check before, and one that fails `promise_never` is now denied on that failure.
  Their report rules move the same way (`not_evaluable` for the two newly held, and
  `promise_never`'s own verdict). A record at the engine's taxonomy is unchanged.
- Fixed (hold A): the caps window no longer holds when a record in it carries a
  `spend_minor` that differs from its `amount_minor`. That hold (caps `not_evaluable`, so the
  check escalated with an approver and was refused without one) covered Go's own reading of
  the stated amount. The window now sums a history act as the engine does: under a fold that
  counts executed acts (spend.weekly/3.1.0, everyday 0.3.6 to 0.3.8) at its stated
  `amount_minor`, and under any other fold (spend.weekly/3.0.0 and 1.0.0: everyday 0.3.4 and
  0.3.5, seller 0.1.0 and 0.1.1) at its `spend_minor`. Outcome change: a check with such an
  act in its window is now decided on the total, so it passes (allow) or fails the window
  limit, where it was held before. Two cases stay stricter than the engine, which leaves
  spend out of the total there, and are pinned in `KNOWN-DIFFERENCES.json`: an accepted act
  with no `spend_minor` is counted at its stated amount (0 when that is negative) under any
  fold, and under spend.weekly/3.1.0 an act whose spend is above its stated amount is counted
  at its spend.
- Fixed: a history cancel or refund whose capsule chains `supersedes` to a charge no longer
  takes that charge back out of the window. The engine's records of a history act carry no
  chain, so it reads every such reversal as unlinked; Go read the capsule's chain and linked
  it. Outcome change: the window total no longer drops by the reversal, so a check that
  passed on the lowered total can now fail the window limit (escalate, or refused with no
  approver). A ledger capsule's own chain is read as before.
- Fixed: the caps window reads times to the microsecond, as the engine's Python datetimes
  do. An act within the same microsecond as either end of the window was counted by one and
  not the other when its timestamp carried more than six fractional digits. No capsulectl or
  capsule-emit release writes more than six, so no capsulectl check changes.

## 0.1.2 — 2026-10-23

An additive API change. No outcome, constraint, label or written report changes, and the
packs and definitions are those of 0.1.1.

- Added: `CheckReport.RefusedFor`, the cause of a refusal with no rule failed, set whenever
  `CheckReport.Refused` is. It is one of `RefusedHeldCaps` (caps could not be evaluated over
  the history and the class has no approver, #216), `RefusedNotEvaluated` (a check that
  fails closed could not be evaluated, #137), `RefusedTaxonomy` (the record was sealed at
  another action taxonomy than the rules') and `RefusedDealConflict` (the record is in no
  single deal, #127, with caps held and no approver; a would-allow in no deal with nothing
  held is not_evaluable and not refused). Like `Refused`, it is not part of the written
  report. A caller can now show the real reason for a refusal without inferring it from the
  rules.

## 0.1.1 — 2026-10-23

Both changes are to wording and labels. No outcome, constraint or exported API changes, and
the packs and definitions are those of 0.1.0.

- Changed (capsule-engine#210, switch-over gate 2): a record or history act whose disclosed
  body is not the one its capsule seals is refused with the reason first and the id and
  digests last, so a caller that shows only the first few hundred bytes (capsule-cli shows the
  first 300 of a checker's stderr) still shows a refusal. `DecodeCheckInput`,
  `DecodeCheckInputRecord`, `DecodeRecord` and `SaleBundle.Check` now return "the record's
  body is not the one its capsule seals: the disclosed agent_input digests to X, not the
  header's agent_input_digest Y", in place of
  "record: the disclosed agent_input digests to X, not the header's agent_input_digest Y: the
  body is not the one the capsule seals". `DecodeHistoryAct` returns "a history act's body is
  not the one its capsule seals (act ID): ..." in place of "history act ID: record: ...". A
  header with no agent_input_digest reads "... is not bound to its capsule: the capsule
  header has no model_attestation.compute_attestation.agent_input_digest". Every other
  refusal of a history act also leads with its reason and names the act after it, as
  "a history act's capsule header has no operator (act ID)".
  Another record of the same deal in a bundle (any bundle input with `records` and a
  deal, not only a sale bundle) reads "the body of a record of the deal is not the one its
  capsule seals (record ID): ..." in place of "record ID of the deal: record: ...".
- Changed (capsule-engine#217): `Report` labels a held caps window with an approver, where
  nothing failed, with the escalation: `CheckReport.Decision` is `escalate` (it asks for
  approval), no longer `not_evaluable`. This matches the Python engine's
  `GuardDecision.verdict` at the same commit. With no approver for the class the window is
  still refused, labelled `not_evaluable` with `CheckReport.Refused` set, as in 0.1.0; a
  record in no deal (`deal_id` conflict) is still labelled `not_evaluable`.

## 0.1.0 — 2026-10-23

The first release of the module `github.com/action-state-group/capsule-engine/go`: the
Go guard, moved into this repository with the fix below and the caller-side parameters in
`README.md` ("What the caller decides").

The module carries its own `LICENSE` (Apache-2.0, the repository's), since a Go module zip
holds only the files under `go/`.

- Packs: asg/everyday/0.3.4-0.3.8 and asg/seller/0.1.0-0.1.5, at the digests
  in their PROVENANCE.json.
- Definitions: the 48 (id, digest) pairs in `portedDefinitions`.
- Caught up with the guard as the consuming product had it through
  7a32191, its last guard change before rc21. The tests now take asg/everyday/0.3.8 and
  asg/seller/0.1.5 as the current packs, with the everyday 0.3.8 fixtures
  and their parity run at 0c93a58. There is no guard code change.
- Fixed, against the Python reference (capsule-engine#214, groups 3 and 4):
  a purchase whose caps window the history cannot decide is no longer
  allowed. With nothing else failing, the engine escalates when the class
  has an approver and refuses otherwise. `Report` still labels it
  `not_evaluable`, as the engine's `GuardDecision.verdict` does; when the
  class has no approver (`external_commitment.other`), the refusal sets
  `CheckReport.Refused`.
