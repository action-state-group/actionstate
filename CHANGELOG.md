# Changelog

## Unreleased

- **The plugins read files and pages from logs in the newer format** (`mmr-profile-01`). Update `capsulectl` to v0.1.27
  and the plugins together, on every machine that checks files you receive, before anyone sends you one from a newer
  log. `capsulectl` v0.1.26 installs these plugins only with `--allow-version-mismatch`. After an update of `capsulectl` alone, installed plugins
  of 0.45.0 and earlier keep running with a warning and still report such a file as changed after it was locked, even
  when nobody changed it. Files made by earlier versions are read as before; nothing has to be converted.
  A deal copy with the holder's witnessed chain is checked in the format the chain names. Logs these plugins start are
  in the older format, so older versions still read files from them (action-state-group/capsule-evidence#1167).

### Changed: capsulectl requires evidencebook v0.27.0 and capsule-cli v0.1.13

- `capsulectl-deal` takes the root module's journal gap view (#1582): an act is refused with "the act is not authorized: could not check: ..." when a step of the deal's own that can change its authorization is missing, withheld or out of order, and a pick by place is refused when a record the journal lacks stands between the pick and the last options list the journal holds before it (or the journal's start, when it holds none), so the list it names may be a newer one. It also keeps two identical steps of one deal apart (#1597).
- The plugins build against capsule-cli v0.1.13, the core released with them. Coming from capsulectl v0.1.11, the core also changes what verification accepts (v0.1.12): for example, a `ledger` profile that pins any key now holds disclosure lines to its pins. Read the [v0.1.12](https://github.com/action-state-group/capsule-cli/releases/tag/v0.1.12) and [v0.1.13](https://github.com/action-state-group/capsule-cli/releases/tag/v0.1.13) notes; v0.1.13 fixes a data race when two command trees are built at once.
- `capsulectl book --help` and `capsulectl deal --help` now list only that plugin's own commands (capsule-cli#722). Core commands still run there, and `capsulectl --help` lists them.

### Fixed: `deal standard-history policy`, `declare` and `rules-verdict policy` write under the deal store's lock

- The three commands that change the History card's settings now take the lock `tick`, `respond` and `card` hold, so a tick or a card build can no longer land between the policy's change time and its window, and one command can no longer write back settings it read before another's change (#1602). A command waiting on the lock gives up when its context ends.
- `capsulectl --help` and `capsulectl plugin ls` no longer list `reconcile` under `deal`: the old name of `deal audit-host` stays hidden, as `deal --help` already shows it (#1606).

### Added: `capsulectl-actionstate`, a check plugin that answers check-plugin/v0 with the published rules check (#1298)

- A third launcher in the `capsulectl` module. A profile's `rules_checker` pin runs `<absolute path of capsulectl-actionstate> check-plugin --pack <id> [--limits <absolute path>] [--unchecked-caps per_action,window]` with `"protocol": "check-plugin/v0"` and `"send_payload": true`; the action's payload is an `external-check-input/v0` document. The plugin runs capsule-engine's guard check and answers `allow`, `refuse` or `ask_human` (a ruleset that could not decide is a `refuse`), with one reason per rule that stands against the action and, when the check ran, the ruleset id and definition digest in the last reason. A payload that is not a valid `external-check-input/v0` document is a refusal with code `input_invalid`; a pin that breaks the contract (for example a relative `--limits` path) makes the plugin fail, which the core records as a refusal. A ruleset that could not decide is a refusal with code `not_evaluable`, not a question for a person (the deal checker's adapter asks a person instead). The pin, not the payload, chooses the pack and the limits. It reads no store and no profile.
- This is the check-plugin answer only: the `capsulectl actionstate check` verb, limits commands and the admission step come later.

### Changed: the capsulectl release notes and README say not to install `capsulectl-actionstate` over the actionstate.ai plugin (#1298)

- The launcher's handshake name `actionstate` is the name of the plugin the actionstate.ai install page places, so installing one into the same plugin folder replaces the other, in either order (when the actionstate.ai installer later writes its plugin to the same path, a profile's `rules_checker` pin naming that file stops the check with an error, and pinning the actionstate.ai plugin does not restore it because that plugin does not answer the rules check: reinstalling this launcher does, with a new pin if its version changed), and the public launcher answers only `check-plugin/v0` and the hidden `guard check`. The release notes and `capsulectl/README.md` now say so.

### Changed: the capsulectl release builds, attests and lists `capsulectl-actionstate` (#1298)

- The `capsulectl/v0.1.15` release carries `capsulectl-actionstate-<version>-<os>-<arch>` for linux/amd64, linux/arm64 and darwin/arm64 beside the book and deal launchers, built by `release-build.sh`, covered by the one attestation bundle (published also as `capsulectl-actionstate-<version>.sigstore.json`), listed in `SHA256SUMS`, and installed by `capsulectl plugin install` like the others. The release set's list of required assets is unchanged until a release set carries a release built with it; the actionstate.ai install page does not install the launcher yet.

### Changed: `deal report --html` checks the pinned witness by default (#1622)

- `capsulectl deal report --html` on an x-deal-v1 deal now checks your book's witness time, offline, against the witnesses your profile pins (its checkpoint witness, and a joined host's) when you pass no `--witness-directory`, so a page for a book a witness has receipted says the witness vouched instead of "not checked here" (evidencebook#1622). The page names the witness by its endpoint host. An explicit `--witness-directory` still wins. A profile with no pin reads as before. For a book whose stamp no witness receipt covers yet, the verify report now reads `withheld` ("no witness receipt is held for this checkpoint yet"), never verified; the page still shows "not checked here" until the viewer says so. A shared copy never carries it.

### Changed: capsulectl v0.1.14 requires capsule-cli v0.1.14

- The plugins build against capsule-cli v0.1.14, the core released with them. The core adds History checkers: a plugin can declare a checker for the card of a served History answer, and `verify --history` takes the card's decision from it. A card whose checker cannot decide is not accepted, with nothing failed (exit 3). `record action` and `record answer` now refuse to run, before any check plugin starts, when neither `--operator` nor the profile gives an operator, and an unknown command of an installed plugin lists that plugin's commands. Read the [v0.1.14](https://github.com/action-state-group/capsule-cli/releases/tag/v0.1.14) notes.
- The book plugin's report page embeds capsule-viewer 0.36.0 (#1633).

### Changed: the synthetic monthly compliance report seals its deployer and agent under test (evidencebook#1681)

- The synthetic monthly compliance report (the generator behind the presentation fixture `5-monthly-compliance`) seals who the deployer and the agent under test are, as the Result member `x-deployment` (`{"deployer": "Example Deployer (synthetic)", "agent_under_test": "example-agent (synthetic)"}`), display-only. This seals the field only: the viewer's spec list and the page's Deployer and Agent under test lines read it from capsule-viewer go/v0.37.0 (capsule-viewer#1464), when the Result carries `x-deployment`, in the pages built with that viewer.

### Changed: `deal pin` and `deal doctor` take over what the core's `profile update` and `doctor` did for a deal profile (capsule-cli#837, #838)

- `capsulectl deal pin --materiality FILE|builtin:neutral|""` and `deal pin --rules-checker FILE|""` replace or clear an existing deal profile's materiality predicate and legacy rules checker. The core's `profile update` no longer takes `--materiality` or a legacy `--rules-checker` file (a check-plugin/v0 checker is still pinned, changed and removed by `profile update --rules-checker`, which `deal pin` refuses to touch); `deal init --materiality` is unchanged. The sealed not-checked reason for a changed checker now names `deal pin --rules-checker`.
- `capsulectl deal doctor` reports the profile's materiality pin: a notice when none is set, the predicate's name, version and digest when it is good, and exit 3 with the reason when it cannot be read or no longer matches its pin. The core's `doctor` no longer reports it.
- capsulectl builds against capsule-cli's trimmed base package: `CheckResult`, `DiscriminatorValues` and the deal check code are read from `resultplugin`, `contractplugin` and `dealcheck`.

### Changed: your own x-deal-v1 report page carries the checker of each check capsulectl ran (#1617)

- `capsulectl deal report --html` on an x-deal-v1 deal now adds `by` (`capsulectl`) and `at` (the UTC time of that run) to each of the embedded verify report's record checks that ran (`producer_signatures`, `interval_coverage`, `graph_closure`, `per_record_membership`, `checkpoint`, status pass or fail). A page runtime that reads them (capsule-viewer#790, after PR 1437) says "Checked by your capsulectl at <time>"; an older runtime ignores them. A check that did not run, the witnesses entry, a copy for the other side or an adjudicator, the History page and the x-deal-v0 pages carry neither field.

### Fixed: `deal` refuses a second database in a directory whose History card settings another database owns

- The History card's settings (`standard-history.json`, its policy and cut files) sit beside the deal database while the writer lock is per database file, so two profiles whose databases shared a directory shared the settings under different locks (#1608). The first settings write now records the owning database's file name in `standard-history-owner` (so moving the directory keeps its owner), and any other database is refused, with a message naming the directory and the owner, on every command that reads or writes them and on opening the store; `deal init` refuses such a directory before it writes anything. If the owning database no longer exists, the next database that writes takes the directory over. A store made before this change has no owner file and keeps working until its first settings write claims the directory. No shipped flow puts two databases in one directory (`deal init` makes `<dir>/deal.db`); only a hand-made profile did.

### Changed: the synthetic monthly compliance golden states the facts its page header asks for (#1625)

- The synthetic monthly compliance report (presentation golden 5) now states the facts its page header asks for: an evaluation suite (`x-evaluation-suite`), a judge pin whose components sit on every judged report and recompute to its digest, and a rubric version in the wording pack, each labelled synthetic. The page's Evaluation, Judge and Rubric lines read those values instead of "not stated" ([#1625](https://github.com/action-state-group/evidencebook/issues/1625)). Deployer and Agent under test are sealed by a separate member (`x-deployment`, [#1681](https://github.com/action-state-group/evidencebook/issues/1681)).

### Changed: the Outcomes monthly report fixtures write contract-report/v1

- The Outcomes monthly report fixtures and the presentation-goldens generator now write the empty `contract-report/v1` block with an outcome wording pack (`layout.grouping` "lines") instead of the older `outcome-report/v1` block (evidencebook#1619, capsule-viewer#97).

### Changed: the report module reads `CheckResult` and `DiscriminatorValues` from capsule-cli's plugin packages (capsule-cli#837)

- The report module builds against capsule-cli's trimmed base package: `CheckResult` now comes from `capsule-cli/resultplugin` and `DiscriminatorValues` from `capsule-cli/contractplugin`. No behaviour change.

### Added: the report page input `you_chose`, a one-day case-set lead-in and simulated payment words (#1682, #1683, #1686)

- `capsulectl deal report --html` on an x-deal-v1 deal gives your own receipt page the array of what you chose, as the page input `you_chose` (one full phrase for each answer, such as "you chose Buy anyway"; empty when there is no choice to show). A copy for someone else carries neither the input nor the words (evidencebook#1682).
- A case-set report whose period is one day reads "whose first source row is on <date> (UTC)" instead of "whose first source row is on <date> to <date> (UTC, both days included)"; a longer period is unchanged (evidencebook#1683).
- The payment line of a card says "a simulated payment: no money moves" when the sealed rail is `simulated`, and names x402 as "on the x402 rail (an online payment standard)"; a missing rail adds no rail words. The seller's "Payment received" line says a USDC amount as the card does, "$0.50", instead of "0.50 USDC" (evidencebook#1686, capsulectl's part: the workshop still has to set `recourse.rail` to `simulated` in the pay check's input, which the card reads, and pass `deal settle --rail simulated`).

- The witness and countersign table in `capsulectl/skills/deal/ASSURANCE.md` now says what each keeps and publishes (evidencebook#862, acceptance 3).

### Changed: capsulectl links capsule-cli 0.1.15

- `capsulectl deal verify --bundle --countersign-directory` no longer reports `"independent": true` for a countersignature whose signer matches no record key: the entry omits `independent` and carries `detail` "signed by a key not tied to any record key in this Bundle" (capsule-cli 0.1.15, agent-action-capsule#929). Read `state`, and never treat an absent `independent` as false or true. The fixture the report is tested against is refreshed to match (capsule-viewer#1547).
- A deal receipt page embeds the verifier's report, which now records that the bundle was checked against `draft-mih-zhang-agent-disclosure-bundle-03` where it recorded `-01` (capsule-cli 0.1.15). That is the only change in the pages' text; the page goldens are regenerated for it.
- The pin moves from capsule-cli `v0.1.15-0.20261213084936-f34d7ab3e3e4` to the released `v0.1.15`; capsule-cli's own changelog lists the rest of the release.

### Changed: capsulectl pages are built with capsule-viewer 0.37.0 and the report module of that viewer

- Report and receipt pages carry the capsule-viewer 0.37.0 runtime. Visible wording moved with it: the Outcomes headline reads "Could not decide: N." where it read "N could not be decided.", a conversation the judge could not decide reads "could not decide". A report in the EU AI Act layout whose Result carries `x-deployment` shows the deployer and the agent under test, each only when it is a non-empty string, "as the producer states" (capsule-viewer#1464).
- The old EU AI Act presentation path is gone from the viewer (capsule-viewer 675c18253, 666223b26): a Result that carries only the old block now shows the generic report, and the unified report format still supports the EU and Outcomes layouts.

### Changed: capsulectl pages are built with capsule-viewer 0.40.0

- Report and receipt pages carry the capsule-viewer 0.40.0 runtime (it moves the pin from 0.38.0; 0.39.0 was never pinned here). Pages say "capsule-viewer 0.40.0 at 38e9317cc335". The receipt's "Checked by" and "Rules" headings no longer appear twice, the technical-details headings are readable, and the print view keeps its heading contrast (capsule-viewer#1526).
- A value band reads as its floor and "tier" (for example "Size: 100 sat tier.") where it read "Size: 0.000001 to under 0.00001 BTC.", and an amount reads in one unit, "1,500 sat" (capsule-viewer#844).
- A report's summary line says "0 not applicable, no verdict" where it said "0 did not apply", and a requirement with no claim for a conversation reads "no claim" where it read "did not apply" (capsule-viewer#1494).

### Changed: capsulectl pages are built with capsule-viewer 0.41.0

- Report and receipt pages carry the capsule-viewer 0.41.0 runtime (it moves the pin from 0.40.0). Pages say "capsule-viewer 0.41.0 at 89eb92ccc1f0". The viewer's own changes in this release include a receipt that prints the independence sentence and amounts (capsule-viewer#1542) and one source-mark scheme for the receipt (capsule-viewer#1535).

### Fixed: a deal's counted counterparty book no longer depends on log id order

- The x-deal-v1 profile reads the other side's book from the agreement the holder's own records name in `seen`, else the one it received first, instead of the lowest log id. A second agreement for the same offer therefore no longer replaces a finished deal in the holder's report, in the exported counterparty half or in the adjudicator's full answer.
- `capsulectl deal receive` says, for a second agreement for an offer and for two different records for one place in a book, that the record is kept and not counted and that a resend is not what to ask for, in place of "ask them to send it again". Whether the report also shows a second agreement is a separate change.

- `capsulectl-deal deal check --summary` prints the card, its options and the ids without the long rules, materiality and differences blocks, so the approval question is not buried in rule output (#1701). The deal skill runs the check with it, shows the card alone first, and discards an answer typed before the card was shown; the not-applied answer lines now say only that the answer authorized nothing (#1702).

- `capsulectl deal decline --help` shows `--request-digest string` as the flag's
  placeholder, and retrying a held request that was answered with something other
  than a refusal gets an error instead of being signed again as a refusal (#1703).

- `capsulectl deal respond` keeps a held request per requester, so two requesters
  sending identical bytes have two holds, each with its own decision (#1699).
  `deal decline` takes `--requester KEY`, needed only when more than one
  requester has held those bytes. A requester asking again for what was declined
  gets the same signed refusal, byte for byte, instead of an error; a refusal
  recorded by an earlier release is signed again.

### Changed (docs): a disclosure pack member may list the settlement count

The disclosure pack profile v0 lets a member list `settlement-disclosure/mesh-v1`, a responder's signed count of the settlements its wallet reported terminal on one rail (either side, distinct by payment hash), in the `identified` tier, named by its definition digest (section 3), so the signed policy states that disclosure and a verifier can tell a refusal that withholds it. It applies to `full_history` (section 6). Strangers and `under_contract` stay closed to it. The vectors (`testdata/disclosure-pack/`) add its definition to `known_definitions`, a member that lists it, an earlier Mesh shape sharing Service History that reads no settlement count, members that list it for strangers or under contract (refused), and its `policy_mismatch` cases (#1868).

The hourly `hosted sellers version` check now runs here (the schedule in evidencebook-skills is off), and its guard accepts the repository's name before and after the rename. The quickstart runbook's step 3 points to the `outcome-pack-author` skill for rules of your own, a paragraph adapted from evidencebook-skills pull request 1009 by Steven Mih.

- The deal and report code moved into `deal/` and `report/` (evidencebook#1293). The `capsulectl-deal` launcher, `internal/deal`, `dealprofile`, `dealprofile/xdealv1`, `deal` and the deal scripts are the Go module `github.com/action-state-group/evidencebook/deal/go`; `capsulectl-book`, `internal/book`, `scripts/bookdemo` and the report package are `github.com/action-state-group/evidencebook/report/go`. The Rust crate `evidencebook-deal` is `deal/rust`, the Python distribution `capsule-evidencebook-deal` is `deal/python`, and the deal skill is `skills/deal` at the repository root. `capsulectl/` keeps `capsulectl-actionstate` and the release scripts, and one `capsulectl/v*` release still builds all three launchers from one core version, which `capsulectl/scripts/check-core-pins.sh` checks. The Go packages the launchers share live in the private module `internal/plugin`. No tag was cut for the new module paths; the root module no longer carries the deal packages, so a consumer of `github.com/action-state-group/evidencebook/deal` or `/dealprofile` moves to `.../deal/go` once a tag exists.
- `capsulectl book report build` on a bundle whose checkpoint carries no signature keeps reporting INCOMPLETE with the unmet claims (exit 3), now naming the checkpoint, interval coverage, per-record membership and producer signatures, as it did before the core pins of #1950: the report package accepts agent-action-capsule's withheld coverage claims only for that one case, and names the unsigned checkpoint before any other verification failure. No page is written.

- `capsulectl-book` takes `--record-key ml-dsa-65|ed25519` on `store init` (through the core) and `book window init`: a new store can sign its records with an ML-DSA-65 key kept in the store's directory (its creation notice goes to stderr). A store's record key is fixed when it is created: asking for a different one on an existing store is refused and changes nothing. Without the flag a new store signs with Ed25519 as before (evidencebook#1355).
- `capsulectl-book report check` and `report build --seal` read a page's ML-DSA records under the profile's `trusted_cose_keys`, and `report coverage` names `--candidate-key-file` when an ML-DSA record's key is missing (evidencebook#1355).
- `capsulectl-book report build` takes `--candidate-key-file` (repeatable) and, with `--seal`, uses the profile's `trusted_cose_keys`, so a report over a book signed with ML-DSA builds and is sealed instead of being refused as INCOMPLETE (evidencebook#1355).

- `report.View` takes `ProducerKeys`, the public COSE_Keys the caller accepts for ML-DSA producer signatures, so a report over records an ML-DSA-65 or ML-DSA-87 key signed, and the receipts it carries, are checked under them instead of being refused as unverifiable; without a matching key the page is still refused, never read as verified (evidencebook#1355).

- `capsulectl-deal deal note --kind payment_received|delivered` takes `--candidate-key-file`, the public COSE_Key of an ML-DSA-65 or ML-DSA-87 signer of the buyer's `--terms` leg, so a seller can answer an ML-DSA terms leg; without the key it is refused as unresolved, never taken on trust (evidencebook#1355).

- `capsulectl-book report coverage` takes `--candidate-key-file`, the public COSE_Key of the ML-DSA key that signed a holder's window records, so a report over ML-DSA windows can be checked on its own without a profile; without the key those records are not checked and the range is not called covered (evidencebook#1355).

The deal profile's personal-data scan no longer refuses a model reference such as `Qwen/Qwen2.5-0.5B-Instruct-GGUF@9217f5db/qwen2.5-0.5b-instruct-q4_k_m.gguf` as an email address or its digits (a commit hash) as a phone number: the `@revision/path/file.ext` run, with a dot-free revision and a path that ends in a file name, is not read by the email or phone scan. A real address beside it or an address-like run that is not a model reference (`a@gmail.com/x.y`, `m@rev/f.ext/sub`) is still refused, and so is a phone number that starts before the `@` or runs past the token (evidencebook#1674).

- `deal report --html` no longer reports a witness time `withheld` when a newer stamp's receipt carries no registration time but an older stamp's receipt from the pinned witness does: the page now ranks stamps by a receipt that verifies under its directory and supplies a time; `checkpoint proof` ranking is unchanged (evidencebook#1680).

- `capsulectl-actionstate` answers capsule-engine's `guard check`, so a profile
  whose rules checker pins the launcher (no `protocol`) is checked by `deal check`
  as one pinned to `capsule-engine guard check` is (#1694).

- `capsulectl deal refuse` signs the refusal of a request the responder did not
  run (`request_unauthenticated`, `capacity_exceeded`, `request_malformed`,
  `derivation_unsupported` or `policy_declined`) with the profile's key, as the
  flat evidence-interop JSON reply `deal respond` writes for an evidence-interop
  request. It records nothing in the book (#1695).

### Changed: the skills tree follows the evidencebook-skills commits merged after the import pin (#1705)

- Weekly calibration: the run passes every drawn report and rating to `capsulectl calibration summarize`, which scores the pairs (capsule-cli#702), instead of filtering them by label first; it calls the verb once per judge pin and clause for the sealed per-clause k of n, checks every answer before sealing the ratings, summaries or Close, and its log counts the not_evaluable, out_of_scope and unrecognized pairs the verb leaves out (#787).
- Pack chart views: the local list of chart wording keys is gone; which keys are drawn is capsule-viewer's (#780).
- ARD demo: the countersign line prints capsulectl's own sentence of what the countersignature covers, in place of the
  demo's wording (#785).
- ARD demo: `reset` also checks the sellers' MCP ports, and the DNS-AID zone is read in one place (#788).
- tau2-live: a case is rolled up by the shared all-of rule, so a criterion with no verdict or an unknown one is refused
  (#788).
- Backfill: `source_ref.digest_alg` is now written `SHA-256`. Runs written before say `sha256`; both are the same
  digest, and a resumed run skips what either imported (#788).
- tau2-live: `report.py` writes capsulectl's own report page for the deal and the airline's column links it, and the
  report page's notes match what the demo does (#779).
- `terms studio`: the Studio input gives each pack's entry `result_sha256` (the SHA-256 of its result.json) instead of `bundle_digest`, so the switch reads "result SHA-256", not a false "bundle digest" (a terms Result has no sealed bundle). This needs capsule-viewer 0.38.0 or later (capsule-viewer#1483): `--viewer` refuses an older build, or one whose version it cannot read, saying so (#1237).
- Skills tree: the plugin install script for capsule-cli's own plugins, the legacy rules checker pin verb, the terms checker install path under capsulectl's trusted plugin root, backfill-only vectors from capsule-viewer, a one-day period title, a quieter `--main` quickstart set-up and the Chrome-read guide check (evidencebook-skills 7a0e7ef, 48c36f4, 702182c, 4fdebd2, 9161896, 101507f, 796cd14).
- Pack chart wording: the words a pack declares for its calendar and timeline (`calendar.activity.*`, `calendar.class.*`, `calendar.legend.*`, `lane.<id>.title`) are now entries of the pack's own wording pack (`compiled/wording.en.json`), the only place the viewer reads them, so the report page says "conversations" or "sessions" in place of its default "cases". `chart-views/v1` in `presentation.json` carries the charts alone; a block that still carries `wording` is refused, so recompile an older pack. A declared key that collides with a different template entry, or that the page would refuse, fails the compile (and `validate`) before any file is written (evidencebook#1845).

### Changed: the NOT INDEPENDENT countersign line names a record-signing key

- `capsulectl-deal`: the `NOT INDEPENDENT` countersign line now reads "countersigned by a key that signs a record in this Bundle" instead of "the producer's own key", which was wrong for a second party whose key signed a record in the Bundle (capsule-cli 0.1.15 reports `not_independent` for any key that signs a record; [#1711](https://github.com/action-state-group/evidencebook/issues/1711)).

- The deal skill's purchase procedure now says what a buyer with no admission rules pack does, known shop or not: it stops before the offer, tells the person nothing was ordered or paid, and never writes or picks a pack, instead of dead-ending at a refused offer (evidencebook#1715).
  A hand-run guide for it, `capsulectl/skills/deal/RUNBOOK.md`, and a script that prints the Goose Desktop recipe link, `capsulectl/skills/deal/goose/recipe.py`, ship with the skill, with a locked Claude Code adapter (`capsulectl/skills/deal/goose/acp/`) so the hand run's agent is a clean buyer.

### Added: a deal pack takes judged rows and `ask:` (#1724)

- A `scope.kind: deal` pack accepts `tier: judged` rows (no `check`; `proves` names the sale fields the judge may read), a pack-level `judge: {model_id, min_confidence?}`, an optional `sample_policy: {sales, seed}` and, on a judged row, `ask: {derivation}`. `ask:` is also accepted on a judged criterion of a report or conduct pack and compiled into its clause. The judge is part of the pack's definition digest; a recomputed pack's digest does not move.
- `terms run` sends no sale to a model unless `--judge live` is given; with it, it says first how many sales (the pack's sample, or `--all-sales`), how many paid calls and about how long, judges each sampled sale on only the fields the row names, marks the row `judged` in the Result, and keeps the model beside the run in `judge.json` (not sealed). A sale the judge did not decide reads "could not decide", and the answer's `asks` lists the Evidence Request each such sale's row names, for the counterparty.
- `terms test` runs a judged row's four labelled sales (`labels.json` entries now carry the sale's `input`) through the same judge with `--judge live`; without it the row is not run and the test is not reported passed. Repeated verdicts are fine; the cases are told apart by sale.
- `terms compare` says "judge changed" (model and route) before any row difference when the two runs were judged by different models, and compares a judged row only over the sales the judge answered in both runs (a bigger sample or a failed call is coverage, not an improvement or a regression; no overlap reads "Incomparable"). `terms publish` ships no labels or fixtures; the published checker reads a judged row as `not_applicable` at the commit.
- The readiness table calls a judged term with four labelled sales "checkable now".

### Added: one wording layer, `wording/en.json` (#1725)

- `wording/en.json` maps each machine enum to one of the four words a user sees: met, missed, could not decide, not this pack's concern (`not_evaluable` and `not_read` read "could not decide", `not_applicable` reads "not this pack's concern"). The enums themselves are unchanged. `compiler/wording_base.py` reads it; the `terms` report page and the readiness table take their words from it instead of their own copies.
- A pack's own wording can no longer override the four: `compiler/wording_pack.py` refuses a `verdict.<enum>` entry that says something else. The two shipped wording packs now say "Missed" and "Could not decide", with their digests updated.
- The terms-pack-author skill names the four words and says to use no other for a verdict.

### Changed: the pack compiler and `report.sh` check a wording pack with `capsulectl book report check-wording` (#1786)

- `compiler/wording_pack.py` no longer keeps its own copy of the viewer's wording-pack rules. `check()` runs `capsulectl book report check-wording --wording FILE --wording-digest HEX`, the viewer's own check, and relays its message as the `PackError`, so a pack the page refuses is refused first and the two cannot drift. The `check` command line of that file is gone; `judge/report.sh` calls the verb itself.
- `pack_compile.py validate`, `pack_compile.py compile` and the pack catalog and listing now need capsulectl v0.1.15 or later for a pack with a report template: `$CAPSULECTL`, else `capsulectl` on PATH. Without one that has the verb `validate` and `compile` stop with the same `{"valid": false, "issues": [...]}` answer saying so and write nothing, and the catalog and listing stop with the error as text. `report.sh` refuses an older capsulectl before it writes to the book. Bad-key refusals keep their place at validate time; their messages are now capsulectl's. A blank word is still refused by the compiler itself.
- The `skills result` check no longer turns red when GitHub never acquires the macOS runner for `macos-bash3` (#1939): that job cancelled with no runner assigned and no step run passes, and a job that started and failed, timed out or was cancelled still fails it, as does a cancelled run.

The skills workflow's capsulectl builds now resolve capsule-evidence's `capsulectl` module at its `main` (capsule-cli's `go.mod` pinned an old commit), print the full commit in the step summary and fail the step when it cannot be resolved (evidencebook#2002). `examples/quickstart/install_capsulectl.sh --main` (the obligations-guide leg) does the same for capsulectl, in a copy of capsule-cli's module files so the checkout stays clean; capsule-cli's own plugins and capsulectl-book build as before.

### Changed: the ARD demo runs a spending limit's rules check through the public launcher, and pins one release set (#1816, #1817)

- `examples/ard/setup.sh` installs `capsulectl-actionstate` from the release set's capsulectl release (manifest digest checked; `--main` takes the release-build.sh build) into `~/ard-demo/bin`, never into the plugin root, and `examples/ard/limits.py` pins that launcher as the buyer's rules checker with `--pack asg/everyday/0.3.8` explicit, the pack's definition digest pinned, and `--unchecked-caps` kept for one limit set alone. `deal check` still seals each finding with its ruleset, definition digest and tier, and the input record.
- `examples/release-set.pin` names release set 4 (capsulectl v0.1.15), the one place the repository's own checks and the hosted sellers' deploy take their capsulectl version; a person's set-up installs the newest published release set, as before.
- Ctrl-C during `setup.sh` now says the set-up was interrupted, instead of saying a step failed and asking for the log.

### Added: the ARD demo's scenario B, negotiated terms (evidencebook#1818)

- `ARD_SCENARIO=b` casts Becket (the buyer), Tallbrook and Sparrow Refurb (the sellers) and the adjudicator; unset, the demo runs scenario A as before. The seed gives Tallbrook and Sparrow their sample deals and backfills Becket's purchases from an operator's sample seller, sealed as "sample history, backfilled by the demo operator".
- A seller answers a buyer's ask with an offer of its own from its owner's offer-terms file (`examples/ard/scenario_b/terms/`), whose terms can depend on the buyer's History card. It agrees to a counter only inside the file's hard bounds: on its own inside `auto_agree` of a file its owner sealed (Tallbrook), or after its owner says yes in a dialog that shows the card rows it relies on (Sparrow, `ard_seller_watch`). Otherwise it declines, signed, and its offer stands.
- The buyer's window asks for an offer (`ard_ask_offer`), counters with only the terms asked for (`ard_counter`, `ard_counter_answer`), agrees (`ard_accept`) and pays the agreed deal (`ard_pay`). It sends the person's signed yes that an amount is within their mandate only for an amount it asks for or is ready to accept, and never a signed no.
- Scenario B's sellers take the MCP endpoint's ask, counter and accept files, each bound to the buyer's key, and the stage serves their listed products and terms.
- `open-windows.py` opens scenario B's four windows (`ARD_NARRATE=1` for first-person narration), and [RUNBOOK-B.md](examples/ard/RUNBOOK-B.md) is the person's run. Tallbrook's owner approves its offer-terms file once in its window: only that yes seals it.
- Becket's backfilled sample purchases are free (0 msat), so they never count toward his 7-day spending limit.
- A ruling against Sparrow on the battery warranty orders a repair, due 14 days after the ruling (`deal ruling --remedy-kind repair --remedy-due`). The case and Sparrow's ruling line name it.

### Fixed: ARD demo lines (evidencebook#1832, evidencebook#1833)

- A seller's payment and delivery lines name their deal, so two deals at one price read as two lines.
- A dispute is dated by the try that sealed it, so a card cut before a later try is said to leave it out.
- "You approved this held order. Paying now." comes before the payment's lines in the payment's answer, not after them.

### Changed (breaking): `capsulectl-book report check-wording` and `report build --wording` refuse a wording pack key the report views do not read (#1821)

- A `calendar.*` or `lane.*` key the report views do not read (a typo such as `calendar.activty.other`, or a lane title whose id is not a view id) is refused, and each one is named: `--wording wording pack carries keys the report views do not read (check the spelling): "calendar.activty.other"`. Before, the page ignored it with no sign that it did. Correct or remove the named keys.
- The accepted keys are those of the capsule-viewer version this build requires (`UnreadReportViewKeys`, since v0.39.0), so a viewer bump can change them. `lane.<id>.title` is judged by its form only: a well-formed title for an id the pack's charts do not declare still passes.
- Requires the report module of #1855. `report check` words the refusal of a file that is not a report page as the viewer's own reason (#1244).

### Changed (breaking): `report` refuses a wording pack key the report views do not read (#1821)

- `report.Build` refuses a wording pack that carries a `calendar.*` or `lane.*` key the report views do not read, and names each one. Before, the page ignored such a key, with no sign that it did. Correct or remove the named keys.
- The accepted keys are those of the capsule-viewer version the module requires (`UnreadReportViewKeys`), so a viewer bump can change them.

- **The x-deal-v0 receipt page is readable in dark mode** (#1824). Its theme now declares the
  colour scheme it follows, so the receipt's text turns light with the dark page, where it had
  stayed dark on dark. Printing under a dark setting no longer prints the header's lines in the
  dark theme's light grey.

### Fixed: capsulectl says each amount in its own currency and scale

- A deal card's limit and floor are said in the currency the user asked in (else the deal's), the amount in the proposal's, and a check's changed terms (price, deposit) each in their own currency. A proposal in another currency is no longer compared to the limit or floor by its integer: it is asked as a changed currency.
- The shared copy's "About to ..." line says the amount in the snapshot's own currency.
- `capsulectl-book backfill` writes an approved ceiling at its currency's scale: 1500 KRW reads "1500 KRW" and 1500 KWD reads "1.500 KWD", not "15.00" (evidencebook#1865).

### Fixed: capsulectl holds a change of currency for confirmation and reads each amount in its own currency

- An intent note that changes the asked currency while a limit or floor stands now waits whole for the user's confirmation (journey version 2): the asked currency and the bounds stay as they were, and the old amounts are never offered in the new currency. The user gives the limit again in the new currency, in a note that says nothing else (a note that also changes the ask, the merchant or the actions is refused), before `confirm_limits` applies it. Records sealed before keep their rebuild.
- Approval and receipt lines and the journey's within-limit check read the limit in the currency it was set in and a snapshot's amount in its own; "within your limit" is said only when both are in one currency.
- Merchant reconciliation reads a limit that is the approval basis in the currency it was set in, so a KWD limit of 1500 no longer matches a KRW charge of 1500.
- The shared-copy protection of the limit and floor reads each bound at its own currency's decimals, and an amount the copy shows exempts a bound only in the same currency (evidencebook#1872).

- Inference-service history profile (docs only): §5.2 says that under `inference-service-history/0` to `/2` the witness receipt count is per copy as the card carries them and that a rejected History counts none, limits the once-per-checkpoint-and-key rule to `/3`, and §9 points at the `testdata/` vector sets; the admission pack profile §3.5 tells callers to count each checkpoint and witness key once before comparing with `min` (#1878).

### Changed: the `inference-service-history-v3` vectors run in Go and Rust

- The Go `inferencehistory` vector test runs `testdata/inference-service-history-v3` (19 cases) beside the earlier sets, reading `witness_receipts` into `Exchange.WitnessReceipts` and comparing `witness_named` and `no_receipt` from `inference-service-history/3`; the Rust `evidencebook-deal` tests run its 15 Standard-level History cases, the pair and the refusal. The root module moves to agent-action-capsule `go` v0.31.0 and `evidencebook-deal` to `agent-action-capsule` 0.20.0, which carry the `/3` profile (#1895).

### Changed: the History card page uses capsule-viewer 0.40.0's module

- `capsulectl-book`'s bundled History card files (`standard-history-VERSION.tar.gz`) now come from capsule-viewer's `go/v0.40.0` release, not `go/v0.32.0`. The page says what each card a user sends carries (capsule-viewer#1098; evidencebook#1899).

The Go, Python and engine code now depend on the capsule-evidence names: `github.com/action-state-group/capsule-evidence/go` v0.8.0, PyPI `capsule-evidence` 0.23.0 and `capsule-evidence-store` 0.0.4 (evidencebook#1903). The engine's retention fold and sale bundle reader take the checkpoint and record public keys (`keys=`), since capsule-evidence signs with ML-DSA-65 by default; a missing key is `not_met` or a finding, never a pass.

### Changed (vectors): a shape for a Mesh key minted for `inference-service-history/3`

The disclosure pack vectors (`testdata/disclosure-pack/`) add the shape "mesh plugin sharing Service History, /3 key", which reads `service_history/5` and `/6` into `identified` (a key serves one revision, so the earlier `/1` shape's `/3` and `/4` do not apply to it), and add those two definitions to `known_definitions`. The two Service History shapes carry `service_history_served`, the definitions the book's key serves, beside `policy` and `reads`. The earlier member and its digest are unchanged (#1907). The profile's section 7 row for `share_standard_history`, the generator and the vectors README now say a shape's `counterparty` is what the migration table reads, not the full signed tier: a counterparty is answered the Service History its key serves either way (section 3).

### Added: capsulectl-deal makes and serves the standard_history/6 History card, and records returns that pair

- `deal standard-history card --derivation standard_history/6` writes the card that counts what `/5` counts plus each deal's rows by kind, its returns, its condition claims and its deliveries as a seller (SH §15). Each row result carries its `kind` (`not_stated` when the agreed row states none) and `stated_by`, each dispute its `row_kind`, and each deal entry its `returns` as of the card's time, paired from the records that exist then and listed in the holder's book's order (SH §15.2). A request naming `standard_history/6` is answered like a `/5` one: the card is as of the newest checkpoint, and the first card answered at an anchor is kept and served again. `/5` stays the default, and `/1` to `/5` cards are unchanged (evidencebook#1916).
- `deal perform --answers RECORD_ID` pairs a return with the other side's: the buyer's `return_used` or `return_unused` and the seller's `return_received_used` or `return_received_unused`, whichever is recorded second. `deal perform` now also prints the sealed record's `record_id`, the value `--answers` takes.

### Added: x-deal-v1 row kinds and returns in the records and the status value

- `dealprofile/xdealv1`, the Rust `evidencebook_deal::v1` and the Python `evidencebook_deal.v1` read a term row's optional `kind` and a return or receipt's optional `answers`, the record id of the other side's record it answers; the schema allows `answers` only on the four return acts (#1916).
- The status value carries each row's `kind` and the deal's `returns`: the buyer's returns and the seller's receipts, paired when one names the other in `answers` and the named one answers nothing itself, never by position. `testdata/deal-v1/status/vectors.json` adds the cases `row-kinds-and-returns` and `row-kinds-and-returns-held-by-the-seller`: an unreceived return, a named pair, a second receipt naming a paired return, a receipt that names nothing, and a chain where a return names a receipt that answers another return.
- `deal.PerformIn` gains `Answers`, sealed in the perform body; an act that is not a return or a receipt is refused with it. `deal.Perform` seals a return only for the buyer and a receipt only for the seller.
- The standard-history reader corpus (`testdata/standard-history-reader`) covers `standard_history/6`, which agent-action-capsule's Go and TypeScript readers now read (agent-action-capsule#992). The Go and TypeScript parity tests run `vectors-6.json` too; Go skips the `/6` cases while `go.mod` pins an agent-action-capsule release from before its `/6` reader.

### Added: `standard_history/6`, the commerce card with counts by kind

- `standardhistory` and the Python `evidencebook.standard_history` derive and check `standard_history/6` (spec/standard-history-v0.md §15, #1916). It is `/5` with four more tallies: `returns` (by who recorded them, with `used_both` and `condition_differs`), `condition_claims` (and how many the holder lost), `deliveries` (confirmed by the buyer, stated only by the seller, or neither) and `kind_not_stated`. A `/6` deal entry carries each row's `kind` and `stated_by`, each dispute's `row_kind` and the deal's `returns`.
- The x-deal-v1 profile gives a term row an optional `kind`. A return is a buyer's `perform` (`return_used`, `return_unused`) and a receipt is the seller's (`return_received_used`, `return_received_unused`); whichever side records second names the record it answers, by record id, in the new optional `answers`. x-deal-v1 records are closed, so a reader from before this change refuses an offer whose rows carry `kind` and a return or receipt that carries `answers`.
- The vectors are `testdata/standard-history-v0/vectors-6.json`, and the counting table and wording pack are `spec/history-frame/standard-history-6-*.json`, pinned in HF §6. The reader corpus's unknown-token cases now name `standard_history/7`.
- `standard_history/5` is unchanged, and commerce requests still name it; #1958 moves the default to `/6`.

### Changed: standard-history /6 states the order of a deal's returns

- SH §15.2: a `/6` deal entry's `returns` list the results that have a record of the holder's side first, each at that record's place in the holder's book, then the results the other side recorded alone, in that side's book's order. The order is not a timeline: `at` gives each result's time. The earlier text placed each pair at its earlier record's place, which fails when that record is the other side's (evidencebook#1916; ruled by Sherlock2 2026-12-16). `/6` is in no release, so the token is unchanged.
- `vectors-6.json`: `return-without-time` lists deal-603's added buyer return before the seller's lone receipt, and two cases on the seller's card are added, `seller-card-return-order` and `seller-card-crossed-receipts`.

### Changed: x-deal-v1 status value returns carry what pairing reads, and ReturnsAsOf re-pairs them as of a time

- Each return side in the x-deal-v1 status value (`StatusReturnSide`) now carries `index` (its place in its own book), `answers` (the place in the other side's book of the return or receipt it answers) and `answers_other` (it answers some other record). They are book-local places, never record ids, so a status opening still carries no identifier that would pair two shelves (design §8.1). The returns are in the holder's book's order: each result with a record of the holder's side at that record's place, then the records the other side recorded alone, in its book's order (standard-history §15.2). They were the buyer's returns first for either holder (evidencebook#1916).
- `xdealv1.ReturnsAsOf` (Rust and Python `returns_as_of`) re-pairs the records that exist as of a reader's time, so a record dated after a card's time is in no pair, and a record it kept from pairing pairs in its place.

- Release set 5 names capsule-evidence/go `go/v0.8.0` (`c4eb14788f32`) beside capsule-emit, and the drift check accepts the `capsule-evidence-go` component: sets 1 to 4 stay valid, and no builder is required to require the new module yet, but one that does must require the set's version ([docs/RELEASE-SET.md](docs/RELEASE-SET.md#set-5), evidencebook#1940).

- The engine's and the judge's copies of agent-action-capsule's Evidence Result schema are refreshed to its head (`f83c10c`), so both accept the applicability, `applicability_as_of`, calibration, dataset, reason, subject bundle and requirements-covered members, and `scripts/check_aac_result_vectors.py` lists no known drift ([#1944](https://github.com/action-state-group/evidencebook/issues/1944)).
- The engine's layer tally cites the action's invocation digests (executions file, row, `capsule_id`) on every UNKNOWN claim it writes itself (no observation, or an unsettled gate), so AAC's head schema accepts it, and says "this run has no observation for this action at this layer" for the missing observation; an observation the caller supplies keeps its own evidence, and one with no evidence is refused. A `Claim` with no evidence is refused. The UNKNOWN and GAP example fixtures cite a digest too ([#1944](https://github.com/action-state-group/evidencebook/issues/1944)).
- The engine's guard-constraint claim cites the decision capsule's `capsule_id` when the constraint record has no `evidence_digest` (an n/a recording defect, or a pass or fail), so every claim cites a digest; a record that has a digest still cites only that. The referee vector for a claim with empty evidence is now refused by Python as it is by Go ([#1944](https://github.com/action-state-group/evidencebook/issues/1944)).

### Added: `capsulectl-actionstate` answers the verbs the Action State install page calls

- `capsulectl actionstate rules list`, `rules compare`, `rules commit-envelope`, `report`, `doctor --install-check`, `presentation install` and `check --emit external-check-result/v0` (#1949). `rules compare` checks an envelope and a comparison against the installed rules (asg/everyday/0.3.8), writes `table.md` and seals the comparison; `report` writes the record bundle, its page and the closing message (`ready.md`), with `--receipts`, and stops when the rules record holds spending limits a person set; `doctor --install-check` checks the plugin, the skill, the rules record (and reports limits a person set) and the deal profile's rules checker pin; `presentation install` writes the plugin's page module beside the launcher. The checkup, statement, limits, receipt, history and dispute verbs of the actionstate-rules skill are not in this release.
- `capsulectl-actionstate guard check --matched-capsule-id` now adds `matched_capsule_id` to dedupe's finding for a repeat in another deal, as capsule-engine's command does (#1698). The member is for the person's own display and is never sealed or sent to a counterparty. Without the flag the result is unchanged. capsulectl builds against capsule-engine at the commit that added the option.

### Added: `inference-service-history/4`, receipt audit counts beside the referee verdict counts (#1953)

- The Inference-Service History profile gains a fifth revision, `inference-service-history/4`: `/3` with the optional counts member `receipt_audit_counts` and the unit `receipt_audits` (§4.3, §5.1, new §5.4). It counts the receipt audits the party that made the request (never the audited node) sealed about exchanges the node served: only `passed` and `failed` (`unverified`, `not_drawn` and `not_audited` never), each attempt once in the period its node's log first commits a result, labelled `self_reported` and signed `requesting_node`. The kinds of check a History counts are now a closed list, `referee_verdict` and `receipt_audit`, each in a member of its own and never added to the other; a History must not carry a count of any other kind (§5.3, SH-16, SH-17).
- `verdict_counts` and the referee verdict vectors are unchanged, so every existing definition digest holds. `/4` pins a new counting table (`811bcc54…`) and wording pack (`ae1a6cd8…`, `/3`'s strings) in the History frame; `/0` to `/3` are unchanged, a node moves from `/3` to `/4` under its key (§6.1 item 10), and `/4` takes over `/2`'s and `/3`'s floor rules. New vectors: `receipt-audit-vectors.json` in `testdata/inference-service-history-verdicts-v0/` (36 cases).

- The admission pack lint, its source schema and the profile doc accept the two card checks `card.verdicts_corroborated` and `card.verdicts_contradicted` (parameter `window`), so a pack can use the engine's coming rows (which record or limit and never decide NO) over a peer's verdict counts (evidencebook#1955, for evidencebook#1954).

`examples/quickstart/install_capsulectl.sh --main` and `examples/ard/setup.sh --main` stamp the main build into capsule-cli's moved core, `capsule-evidence/capsulectl/cli`, so the host and the book plugin report `main-<commit>` and the plugin loads (evidencebook#1966).

### Fixed: a `standard_history/6` card without `disputes.raised.of` fails `denominator`

- The Python `evidencebook.standard_history` check raised `KeyError` and the Go `standardhistory` check panicked on a `/6` card whose `disputes.raised` has no `of`; both now report `denominator: FAIL`, as the capsule-viewer readers do (#1969). The new vector is `raised-disputes-without-of` in `testdata/standard-history-v0/vectors-6.json`.

- The docs no longer point at the archived `evidencebook-skills` repository: the guide links `judge/judges/` and `packs/`, the release-set page says where the pack catalog lives now, and the Goose judge page states its rule without citing a ruling by id (evidencebook#1984).

The skills workflow's `live-engine` job checks out the full history and stops after 15 minutes: pip's `file://` git clone of a shallow checkout looped for about 54 minutes (evidencebook#1986).

### Changed: the release set's packs entry names this repository (#1987)

- `release-set/release-set.json` is set 6 (committed, not cut): its `packs` entry reads `packs/catalog.json` from `action-state-group/evidencebook` instead of the archived `evidencebook-skills` repository, at a `main` commit that carries the same catalog, so the 17 pack ids and digests are unchanged. `scripts/release_set_drift.py resolve --main` and the drift check now see a pack change made in this repository.

- `scripts/pre-push.sh` now runs four of CI's seconds-fast company-specs checks when their inputs change: the vector sets' checksums, case counts and `VECTORS.md` rows, the verification display spec's terms, the judge record schemas' examples, and the TS tests of the moved sets (evidencebook#1988).

- Judge scripts: `get` and `verify` start capsulectl with no plugin roots (each start handshakes every plugin, about ten times the cost of the call itself), and the weekly run reads the book's own capsules eight at a time, in the listing's order. The report and guide CI jobs run faster; no output changes (evidencebook#1992, #1993).

- x-deal-v1 profile text: a `ruling` may carry `challenge_by`, the adjudicator's own deadline for challenging it, and a sealed report's ruled row passes it on; a reader with none shows no date and never takes the dispute window's end for it (evidencebook#2000). capsulectl's adjudicator will default to 7 days from the ruling. The schema, checks and producer follow in evidencebook#2006.

Scenario B on the dollar run orders at the price it negotiated (evidencebook#2030, part 2): the seller that agrees a counter-offer issues the single-use code for the agreed price (a file in its home, which its UCP endpoint reads) and sends it beside its signed agreement; `ard_pay` for an agreed deal orders through the seller's UCP checkout with that code, at exactly the agreed total, and shows the order, the discount line and the linked record. Tallbrook and Sparrow list the dock and the used laptop in their UCP catalogs, and a scenario B listing's price is read from that catalog on the dollar run (one source for a dollar price). The older runs are unchanged.

A seller's UCP checkout takes a negotiated price (evidencebook#2030, part 1: the modules, not yet wired into the counter-offer flow): the seller issues a single-use code bound to the buyer's key, the item, the quantity, the agreed total and the deal's own id when it agrees to a counter-offer; `create_checkout` applies it through UCP's discount extension (`checkout.discounts.codes`), shows the difference as a `discount` total and assigns the deal id; a code works for one checkout, a retry with the same idempotency key gets the same checkout, and any other buyer, item, quantity or a second use is priced at the list with a UCP message. The buyer's `shopper.buy(..., agreement=Agreement(code, deal_id))` accepts only the agreed total through exactly that code under that deal id, before the order and again on the completed checkout; without an agreement a discounted checkout is refused.

- ARD demo: AP2 mandates over the UCP checkout. The seller authorises every checkout answer (`ap2.merchant_authorization`, ES256, its key in its UCP profile) and places an order only on a `checkout_mandate` that the buyer's platform signed over the checkout as presented; the buyer's agent signs one only after the person approved, and none (so no order) without approval ([evidencebook#2031](https://github.com/action-state-group/evidencebook/issues/2031)). The mandate is a plain compact JWS, not UCP's usual SD-JWT; payment stays simulated.

- ARD demo: each seller has its own UCP profile (`/.well-known/ucp`) and serves UCP's catalog tools (`search_catalog`, `lookup_catalog`, `get_product`, UCP 2026-08-25's MCP binding), priced in US dollars, and the buyer's agent can find a product and read the seller's own price through them (`examples/ard/ucp/`; [evidencebook#2028](https://github.com/action-state-group/evidencebook/issues/2028)). Not wired into the main run yet.

- ARD demo: a seller's endpoint serves the UCP checkout (`create_checkout`, `get_checkout`, `update_checkout`, `complete_checkout`, `cancel_checkout`) with our `org.agentactioncapsule.shopping.evidence_link` (the buyer's card pointer, the seller's signed terms and a deal id) and a simulated payment, all in US dollars; the buyer's agent opens a checkout, refuses one whose total, currency, lines, echoed card or linked terms differ from what it agreed, and only then places the order ([evidencebook#2029](https://github.com/action-state-group/evidencebook/issues/2029)). Its answers are checked against UCP's own validator where `ucp-schema` is installed.

- ARD demo: the buyer's UCP purchase as one module (`ucp/demo.py`): reads each demo seller's UCP profile, searches their catalogs, and, only on the person's yes, opens the checkout with our evidence link, signs the AP2 mandate, places the simulated order and checks the order and its linked record; every line it returns says the sellers are demo sellers and the payment is simulated ([evidencebook#2011](https://github.com/action-state-group/evidencebook/issues/2011)).

- ARD demo: `get_order` over the seller's UCP endpoint, with our evidence link naming the seller's signed record of the order by digest (served at `/records/<deal>.json` through `ard_get`); the buyer's agent reads the order and the record and reports a record that is swapped, altered, unsigned or another purchase's as not matching ([evidencebook#2032](https://github.com/action-state-group/evidencebook/issues/2032)). The record is a demo record signed with the seller's key, not yet an Agent Action Capsule sealed by the deal flow.

- Raised the `capsule-evidence/go` pin to the commit that reads the protocol-neutral names of the evidence-link extension (`commerce.deal` and the other `commerce.*` records), in the root module and in `capsulectl`, ahead of the ARD demo's UCP checkout ([evidencebook#2026](https://github.com/action-state-group/evidencebook/issues/2026)).

- ARD demo: a seller's own deal endpoint now also serves its UCP catalog tools (`search_catalog`, `lookup_catalog`, `get_product`) and its UCP business profile at `ard_get /.well-known/ucp`, and a seller's ARD listing can carry the pointer `x-demo-ucp` to that profile; the buyer's reading of the listing exposes it as `ucp_profile` ([evidencebook#2028](https://github.com/action-state-group/evidencebook/issues/2028)). The Lightning run's listing and tools are unchanged.

- ARD demo: Maya's agent can buy through a demo seller's UCP catalog. `ard_ucp_find` lists each seller's own USD price; `ard_ucp_buy` opens the checkout with our evidence link and signs the AP2 mandate only after the person's dialog says yes, places the simulated order and checks the order and the record it links. The stage passes each seller the address its signed terms are served at. Every answer says the sellers are demo sellers and the payment is simulated ([evidencebook#2011](https://github.com/action-state-group/evidencebook/issues/2011)).

`demo.py` and `goose/open-windows.py` now run the dollar run by default (`--rail ucp`); `--rail fake`, `lightning` and `local` are the older msat runs, and `--hosted` with no rail named stays `fake` (the hosted sellers take msat only). The runbooks call the dollar run the main run and RUNBOOK-B.md the older run (evidencebook#2027).

- ARD demo: `demo.py seed|run --rail ucp` and `goose/open-windows.py --rail ucp` start the dollar run (evidencebook#2027): prices are the sellers' own UCP catalog prices in US cents ($240.00 and $200.00), the assessment, limits, invoices and every screen say dollars, the limit tools take cents, and the sellers' admission pack (`packs/ard-demo-seller`) takes USD (tier T0 under $1,000). The Lightning and simulated runs are unchanged; `--hosted` stays on the simulated rail until a release set carries the new seller pack.

The ARD demo's adjudicator window prints the viewer's own words for the shared-operator disclosure (`capsule-viewer-words disclosure --key shared_operator`), once above the cases, instead of a copy kept in the demo; a failing command shows its failure and the line is never left out (evidencebook#1780). `setup.sh` installs that command from the release set's capsule-viewer npm version into `~/ard-demo/viewer-words`.

The dollar run (the default `--rail ucp`) never reads `catalog.yaml`: each seller's title and price for its ARD listing, the stage's catalog route and the catalog's screen come from the seller's own UCP catalog (`ucp/products.yaml`); the older runs still read the stand-in (evidencebook#2011).

The ARD demo's dollar run (`--rail ucp`) now holds an agreed-price scenario B order as the paid deal, so the warranty claim and the return work after it as they do on the simulated rail (evidencebook#2142). RUNBOOK-B.md says which rail each run needs.

The UCP purchase on the demo completes with both AP2 mandates and its order shows the delivery (evidencebook#2011, groups 3 and 4): the buyer's agent signs a payment mandate (`payment.instruments[*].credential.token`) bound to the checkout mandate, the seller's payment handler places the order only on it, and the seller's signed order record carries the digests of both mandates, which the buyer's order check holds to what it signed (a swapped digest is reported). The seller's window marks a placed order delivered (simulated), `get_order` then shows one `delivered` fulfillment event and the fulfilled line, the order check holds that event to the line and quantity bought, and the new `ard_ucp_order` tool tells the person whether the order has been delivered and still matches. RUNBOOK-UCP.md has the new step U5b.

The ARD demo's scenario B notes each deal's product with the deal, so a window that restarts still names the deal's item in a return and an order instead of the seller's default (evidencebook#2146).

The ARD demo's RUNBOOK writes its main path, Runs 2 to 14, in US dollars (the dollar run, `--rail ucp` by default); the older msat figures are one stated variant in "Before you type", and the Real rail section says the one-terminal Lightning run passed on 2026-12-19 (evidencebook#2037, #2027).

The demo seller's window now says when its UCP catalog placed an order: one line each, with what was bought, the total, the order id, the buyer's evidence link and that the payment is simulated. The order notice is a file in the seller's home, so the line is still there after the window reopens (evidencebook#2108).

- ARD demo: `python -m ucp.show profile|search|checkout|record|order <seller> [deal-id]` (run from `examples/ard`) prints the UCP payloads of the UCP run, read only and signed under Maya's deal key: a seller's business profile, a catalog search answer, the checkout with its evidence link and the seller's authorization, the seller-signed order record, and the order. RUNBOOK-UCP.md gains "See the UCP payloads" after U4.
- ARD demo: `python -m ucp.show steps [U1|U2|U4]` prints what Maya's agent sent and received in its last ARD search (U1), UCP find (U2) or buy (U4), as it happened: the registry search, each seller's own listing and signed terms, the UCP profile and `search_catalog`, and the checkout calls including the AP2 mandate. The buyer logs each exchange (no keys) in `<ARD_HOME>/maya/ucp-exchanges.jsonl`, which a reset removes; long strings (a signed checkpoint, a digest list) are cut to their first 60 characters and their length unless `--full`; RUNBOOK-UCP has a "See this step's JSON" line per step.

- Added `docs/spikes/2039-witness/`: the W1 witness spike for the ARD demo, an RFC 9162 receipt verifier with controls against AAC's stamp vectors, and the recorded receipts of ts.isoluce.net compared with AAC's stamp rule (evidencebook#2039).

- Quickstart: `examples/quickstart/install_capsulectl.sh` (release path) takes the capsulectl core and the book plugin from evidencebook's latest capsulectl release and capsule-cli's plugins (judge, calibration, contract, ...) from the newest capsule-cli release built for that core, instead of assuming one version number across the two repositories. It checks each plugin's `core_version` against the core before installing and stops, installing nothing, if no published capsule-cli release has a judge built for that core, so the plugins install with no `--allow-version-mismatch` ([#2048](https://github.com/action-state-group/evidencebook/issues/2048)). Needs capsule-cli's plugin release that reports the core it is built against for every plugin (capsule-cli#878).

- `StandardHistoryCheck` and `ErrMaterialWithheld` are defined by this package, no longer aliases of the store's, so `CheckStandardHistoryMaterial` works against a store release that drops them ([#2079](https://github.com/action-state-group/evidencebook/issues/2079)). A `DealMapping` that returned the store's `ErrMaterialWithheld` returns `evidencebook.ErrMaterialWithheld` instead; the card meaning and bytes are unchanged.

- capsulectl-deal: the rules check no longer refuses every payment once the buyer's history holds a return. An earlier x-deal-v1 `perform` (a return, a receipt or any other act that moves no money) is now read in the rules history as an act of amount 0 instead of a decided commit with no amount (evidencebook#2089).

- The ARD set-up's witness check no longer says the witness "answered but refused" a test stamp when capsulectl got no usable answer (HTTP status 0, for example a receipt signed under COSE alg -19 that capsulectl-deal before v0.1.16 does not accept); it says a test stamp was not completed and names the capsulectl-deal version that ran the check ([#2100](https://github.com/action-state-group/evidencebook/issues/2100)).

- `report`: a case whose `case_bundle` is left out of the copy but whose header and payload commitment are carried is a case "not carried", not a finding: `report coverage` counts it (`not_carried`), its line says the book is not in this copy and is fetched by Evidence Request, and the set's limit sentence names how many cases are not carried. A case_bundle record absent from the bundle is still a finding (evidencebook#2102).

- `capsulectl-book` honors `capsulectl disclose --withhold-payload <record id or published capsule id>` for the profile's own book and for `--case`: the named record's originals stay out of the bundle, each is listed as withheld in the disclosure record, and the bundle still verifies. It is refused with `--payloads all`, with `--attach-input-originals`, and for an id outside the bundle's closure (evidencebook#2102).

- `capsulectl book serve --page <page.html>... --listen <addr>` answers auditors' fetches of the cases a sealed report page lists, over the Evidence Request -05 HTTP API (a manifest at `/.well-known/evidence-manifest` and one POST URL). It opens to anyone only the case bundles that the named pages the book sealed list, by `record_payload/1`. It says at start how many cases each page opens, conversation text included. It answers through the same share policy, conduct packs and windows as `book respond`, and holds the book while it runs, so other book commands on that profile wait until it stops on a windowed store, and stop with an error on a one-book store (`window init --period none`), as serve says when it starts (evidencebook#2125).
- `capsulectl book report fetch --page --checkpoint-key --responder-key --endpoint (--page-case <id> | --all)` trusts a sealed page under the holder's keys, checks each case the page carries, asks the holder's endpoint for a case the page lists but leaves out, verifies the reply, and checks the case. It prints one line per case: carried and checked here, carried and failed, fetched and checked, fetched and failed, reply failed verification, refused, no answer, or not checked. A wrong checkpoint key stops before anything is sent. The endpoint must be https on a public address unless `--allow-private-network` is given (evidencebook#2125).
- `report/go` now requires capsule-evidence go v0.10.0, which carries `record_payload/1`.
- `report.VerifyCaseSet` takes fetched case bundles in `CaseSetOptions.Fetched`: a case the bundle leaves out by its commitment is checked exactly as a carried one once its fetched bundle matches that commitment, and each `CaseLine` carries its own `Findings` and whether it was `Fetched` (evidencebook#2125). A fetched bundle for a record the bundle carries, or the set does not list, is an error. `CaseLine` and `CaseSetOptions` now hold a slice and a map, so Go code can no longer compare them with `==` or use them as map keys.

- CI: the skills workflow installs its git-pinned Python dependencies (capsule-engine and capsule-anchor) through `.github/scripts/pip-install-retry.sh`, three attempts with backoff and a 60 s stalled-clone cutoff, so one transient github.com clone timeout no longer fails the job (evidencebook#2141). The pinned commits are unchanged.

### Changed: capsulectl pages are built with capsule-viewer 0.43.0

- Report and receipt pages carry the capsule-viewer 0.43.0 runtime (it moves the pin from 0.41.0; 0.42.0 is skipped). A receipt's problem row reads "Dispute a term", the case-set report states its verdict counts as a sentence ("1 of 3 conversations met every rule that applied to them"), and a report page names its check and generated times in UTC.

- The terms-pack-report and tau2-live guides now download the capsulectl core from evidencebook's own `capsulectl/vX.Y.Z` release, reading the core's version from that release's `SHA256SUMS`, instead of from capsule-cli's release, which stops carrying the core (capsule-cli#885; evidencebook#2157).

- ARD set-up: `ARD_EVIDENCEBOOK_REF=<commit or branch>` with `--main` builds the book and deal plugins from an unmerged evidencebook ref (#2160).

- capsulectl: the contract vectors test downloads capsule-cli when a clean module cache lacks it, which the move had left red on main (#2176).

The neutrality gate (`neutrality-skills.yml`) now lets a Dependabot pull request that only modifies `go.mod`, `go.sum` or `Cargo.lock` pass without the term list, so Go dependency bumps no longer have to be re-created by hand (evidencebook#2220). Every other Dependabot change still fails closed.

- Test only: the stand-in `gh` in `judge/tests/test_install_capsulectl_release.py` now stops when a checksum cannot be computed instead of serving a `SHA256SUMS` line without a digest, and a failing check prints the `SHA256SUMS` and asset listing each call served ([#2230](https://github.com/action-state-group/evidencebook/issues/2230)).

- `capsulectl deal tick` pending rows now carry `http_status`, the HTTP status the witness answered with (`0` means no HTTP answer was recorded: not tried, not reached, timed out, or a receipt that came back and failed the cadence check), and `permanent`, whether the delivery is never sent again, both read from capsule-cli's `WitnessAnsweredStatus` and `WitnessNotRetried`, so hosts stop reading the pending text (#1242).
- New expert verbs for hosts that kept a copy of these values: `capsulectl deal witness` prints the default witness this build uses (`witness_endpoint`, `witness_public_key`) and `capsulectl book report cards` prints the cards a report may name (`cards`), both JSON and needing no profile (#1243).
- `report`: a carried receipt's module is now chosen with capsule-viewer's `presentation` API (`ParseManifest`, `Describe`, `ResolveManifests`) for every audience in `html`, as the page does, and the local matcher is gone. This can refuse a receipt that drew before: a module manifest that is not a well-formed presentation manifest, a module that matches only another audience or format, a module the page's runtime refuses, and two modules that both draw one receipt are now refused, with the viewer's reason in the message; `ReceiptModuleIDs()` still admits only the unilateral and seller modules (#1236). Charts are filled by capsule-viewer's `chartspec.Fill`; a chart `Fill` does not fill is refused with capsule-viewer's own `chart-unsupported-member` reason in place of the old wording (#1245).

### Fixed: a record value an expression cannot read leaves one claim not_evaluable, and a not_evaluable claim's status follows its evidence state

- A no-judge report (`judge/report_spec.py`) no longer stops on a record value its expressions cannot use (a wrong type, a null, a zero divisor, in a claim's `assert`, `where` or `not_evaluable_when`, a metric's `where` or a threshold's value, or a flatten source's `where`). That claim reads `not_evaluable` (INSUFFICIENT) with the field and a shortened value in its reason in `summary.json`, and the rest of the report is built. A mistake in the spec itself (bad syntax, an unsupported operator, an unknown metric) still stops the report. A threshold with no records behind it stays a zero-rows claim.
- A `forall` claim no longer depends on row order: any row that fails the assert makes it `not_met`, otherwise any unreadable row makes it `not_evaluable`. The legacy spec versions keep their verdicts.
- `compiler/safe_expr.py`: `RecordValueError` (an `ExprError` carrying the field and value) separates a record problem from a spec mistake, and `check_expr` validates an expression's grammar without evaluating it.
- A `not_evaluable` claim's `presentation.status` follows its evidence state: INSUFFICIENT, UNKNOWN, NOT_FOUND (no record found) or WITHHELD (the bundle withholds content the claim needs). A WITHHELD claim uses an `analysis` carrier that says "This bundle withholds content this claim needs, so the claim couldn't be judged." Legacy contract versions keep INSUFFICIENT, and sealed Results are not rewritten.
- A conversation record whose `case` block lacks `benchmark`, `domain`, `task_id` or `trial` now stops the no-judge report with an error naming the record and the missing key, where it was a bare `KeyError` (evidencebook#1908).
- `judge/report.sh` with a no-judge (report-spec/v1) `--spec` now reports a profile that has case books through `judge/run_case_set.py`, as it already does for a judged pack: a quickstart home keeps its conversations in case books, which the book reader (`report_spec.py`) never saw, so the documented command wrote no page there. A profile without case books keeps the earlier path.
- `judge/report.sh` refuses an `--out` that is not named like a page (it must end in `.html` or `.htm`), because a page saved under another name opens in a browser as source.

- A `not_evaluable` claim in a Result built by `judge/result_v0.py` now carries the evidence state its producer reached (`INSUFFICIENT` when the records were found but could not be decided on, `GAP` when none were found, `UNKNOWN` when existence was not established; a judge that was handed the case record and could not decide reads `INSUFFICIENT`, and `UNKNOWN` is what a producer that states nothing and is no judge reads), following agent-action-capsule's `spec/evidence-result-v0.md` section 1 (2026-12-13 ruling). Results already sealed are not rewritten (#1781).
- The hosted demo server's book mode defaults to `shared`, the only mode it serves (#1789).

### Changed: report and capsulectl use capsule-viewer's own reading and page builder (capsule-viewer#842)

- `report` and `capsulectl` require capsule-viewer/go v0.38.0, so pages carry the capsule-viewer 0.38.0 runtime (#1239, #1240).
- `report`: the diagnostic, coverage and case-set banners are the viewer's notices (`emitter.OfflineOptions.Notices`); their wording is unchanged. The exported `report.DiagnosticTitle` and `report.ResultBackfillOnly` are removed (#1239, #1238).
- Backfill-only is read with the viewer's `presentation.BackfillOnly`, which matches member names exactly (#1238).
- `report` reads a page's embedded bundle with the viewer's `emitter.ExtractBundle`; a page with no readable bundle is still refused, with the viewer's reason in the message (#1244).
- `capsulectl`: the History and x-deal-v0 receipt pages are built with the viewer's `BuildOfflineHTML`; their bootstrap script and its CSP hash change, and the visible text does not (#1240).

- examples/ard: a busy demo port is a plain refusal that names the port and how to find its holder (#1746); the ruling lines say no stamp is coming when the run names no witness (`ARD_WITNESS=off`, #1756); the countersigner says it is installing capsule-anchor only when it installs (#1758); the CLI testbed starts each agent in the testbed's own folder, not the checkout (#1757); the sample history's window is 120 s instead of 90 s (#1750); the witness-check test makes its certificate with `cryptography`, not the PATH's openssl (#1759).
- skills/buy-with-evidence, skills/sell-with-evidence: a LIMIT is told exactly as the tool gives it ("deals under 10,000 msat"), the registry is called a local stand-in run by the operator, and a card is called time-stamped only when a tool's line says so (#1743).

The ARD demo's set-up takes the capsulectl core from the release set's `capsule-evidence-capsulectl` entry (capsule-evidence's own release, its own version) and checks its digest against the set, and release set 6 names the `capsulectl/v0.1.16` release graph (evidencebook#1928).

The hosted sellers read the capsulectl core from the release set's `capsule-evidence-capsulectl` entry on a set that has it (release set 6), and from capsule-cli's release on sets 1 to 5; the image's record and the deploy approval name the core's component (evidencebook#1928).

The ARD demo's pin (`examples/release-set.pin`) moves from release set 4 to set 6, published as `release-set/v6`; the hosted sellers' deploy and the demo's drift check read it. The repository's own release checks keep their pin (`release-set.pin`) (evidencebook#1928).

- examples/ard (scenario B, Act 3): Becket returns the item on his deal with Tallbrook, an event on the deal's own id that the shop answers with its own paired record (`return_used` and `return_received_used`). The demo reads `standard_history/6`, and Tallbrook's terms file adds the rule "2 or more used returns in the last 3 months" (14-day returns, refunded after inspection), cited with the file's digest. Only returns both sides record as used count.

- **examples/ard:** the line that says a book is time-stamped and sent to the adjudicator now goes to the party's log instead of the screen, so nothing prints after a run ends (#1902); the agent log says the window drew no form and the question went to chat, instead of reading as a decline (#1839).

- **examples/ard:** `goose/open-windows.py` refuses to open windows on another rail than the one the sample history was seeded on (`demo.py seed` now records it in `sample-rail`), with one line naming both rails; before, a dollar seed and msat windows made every assessment read no history (#1768).

- ARD demo fixes from the demo issues: `reset` waits up to 60 s for Goose to quit and then up to 30 s for the agents' helper processes to exit; the RUNBOOK explains "ruling id", "capsule-anchor", "dependency re-resolution" and "origin/main" in plain words (#1775, #1840, #1838, #1852).
- The ARD demo's History page sends each row's raw amount (with `amount_is_floor` for a card's value band) to the viewer, which draws it with its own `amountText`; the demo's own copy of that text is gone (#1779).

- ARD demo RUNBOOK: Run 2 sets a 1,500 msat limit for one order, so Alder's 2,000 msat order shows the "Needs your OK" line in Runs 4 and 13 and is held in Run 14 (#1844); Run 8 expects the seller's short reply and says the event list is in Goose's folded tool lines (#1898).
- ARD demo set-up: says the scheduler stays on when it turns the Goose extensions off, asks to make the demo's Goose window bigger before choosing the model, and no longer calls a checkout it has just downloaded "already at" its commit (#1898).
- ARD demo seller windows: the "deal agreed" line says the buyer's agreement has arrived, at the time it arrived; the History card keeps the time the shop signed (#1898).
- ARD demo buyer window: under the Claude Code ACP provider, a question such as the spending-limit ones is asked by typed reply at once, without first trying a form that Goose Desktop 1.59.2 declines (after which the window could stop drawing its next reply; #2044).
- ARD demo RUNBOOK: Run 10 expects the adjudicator's "Reading the case" line before the case tool, as its window's instructions ask each time the case is asked for (#2017).

- x-deal payment check: an ML-DSA party's offer and payment legs now verify. The check passes each party's ML-DSA public key to the Agent Action Capsule settlement check as a candidate key and names it in the key policy by its SHA-256 COSE Key Thumbprint, in the Go, Rust and Python implementations; before, it refused the offer's terms leg (evidencebook#1552).
- A counterparty's record that the same JSON writes with other whitespace or escapes no longer breaks `capsulectl deal report --bundle`: the counterparty half carries the record's committed canonical bytes, and a payload that does not hash to its header's commitment is refused with a named reason (evidencebook#1977).
- x-deal-v1 ruling: the optional `challenge_by` member, the adjudicator's deadline for challenging a ruling, must be a UTC time to the second ending in `Z` and later than the ruling's `at`; the `x-deal-v1.schema.json`, the record check and the report's `ruling.challenge_by` carry it. The Python port checks a report's `challenge_by` is a UTC time and accepts the record member; the Rust port refuses both (the ports are frozen, evidencebook#782). A retry of a ruling keeps the first one the case book holds, whatever its deadline (evidencebook#2006).
- `capsulectl deal ruling` now states when the ruling may be challenged: it sets the ruling's `challenge_by` to the ruling's time plus 7 days. A retry of the same ruling, with a new `--out` file or the file the first run wrote, sends the ruling the case book already holds, with its first deadline, not a new one; a ruling sealed before this change keeps stating none. Readers from before this change refuse a ruling or report that carries `challenge_by`, so update capsulectl before you rely on the deadline (evidencebook#2006).

- Documentation: `docs/contributing/jump-start.md`, a guide for outside contributors that walks through the ARD demo, how to take a `help wanted` issue to a pull request, and what contributors do not get (#2066).

- Quickstart RUNBOOK: steps 7 and 10 quote the pages as capsule-viewer go/v0.40.0 draws them (the record counts are shown as run-dependent), and the step 3 paragraph points to step 8a for how to start the agent; the `outcome-pack-author` skill names `capsulectl get --profile <profile> --capsule-id <id>` as the read-only way to read one record (evidencebook#1848, #1904).
- capsulectl-deal: the cadence reads capsule-cli's `WitnessNotRetried` instead of re-reading the pending text (evidencebook#1706).
- capsulectl-deal: a held order's card says "I can't find a payment to this seller in the last N days" (or, for a per-deal finding, "I can't tell whether you've paid this seller before") beside a failed limit when the rules' no-earlier-payment finding failed, even for a seller the deal memory already knows (evidencebook#1857).

- `capsulectl-book report check-wording`, and `report build --wording`, no longer double a word in the refusal of a wording pack with keys the report pages do not read (`--wording: the pack carries keys ...`); `check-wording` now also speaks that refusal, naming the cause and the sorted bad keys instead of the generic "Something in the request was not right." (evidencebook#1926).
- The quickstart RUNBOOK says the release set-up installs capsule-cli's own plugins too, not only the book plugin (evidencebook#1942).

### Added: `terms publish --deploy`, `rollback`, `switch-off` and `lint --deploy`

- `terms publish SRC --deploy --authorship human|model|both --yes` (`model` and `both` also take `--model NAME`, the writing model) runs the checker install and the pin, then seals one signed record with the profile's own key (`capsulectl seal`): the pack digest, the judge pin, the instruments (the checker's digest and the judge's model capture) and the authorship line. Without `--yes` it prints the plan and writes nothing signed. A rehearsal publish is unchanged and never signs or offers a listing entry; a deploy only mentions that your node's own ERC-8004 entry could list the digest and writes none. Evidencebook#1726.
- `terms rollback SRC` puts the digest that was in force before this one back, and `terms switch-off SRC` clears the pin; each prints a plan, acts with `--yes` and seals a record that stays in the owner's own `published/<pack>/` folder with a private `deploy/<profile>.jsonl` at the workspace root (the pin is the profile's, so is the log). Results made earlier keep citing the digest that judged them. Evidencebook#1726.
- `terms lint SRC --deploy` (and the deploy itself) refuses a pack with a judged row until a real `terms run --judge live` at the same digest holds the model capture; a rehearsal's judge record does not count. Each judged row is named. Evidencebook#2152.

### Added: a deal pack compiles to its contract, receipt obligations and history frame

- `pack_compile.py compile` on a `scope.kind: deal` pack now also writes `contract.json` (the Evidence Contract), `receipt-obligations.json` (the contract's own requirements, one per row, under the pack's `definition_digest`) and `history-frame.json` (a History frame instance with one counting cell per row, under the same digest), beside `compiled.json`. `deal` stays the kind; there is no `receipt` or `history` kind. The compile result names `contract_digest` next to `definition_digest`, because the contract schema allows no extra member to carry the pack digest. Evidencebook#1727, part A; composing two packs is not in this change.

### Added: the terms pack the offer names, on `deal report`

- Added (evidencebook#1727, part C): `deal report` on an x-deal-v1 deal shows `terms_pack` (id, version, `definition_digest`) when the signed offer's rows name a deal terms pack (the delivery row's `owed` members `terms_pack_id`, `terms_pack_version`, `terms_pack_digest`), beside the report and never in the sealed payload. A new `--terms-pack FILE` takes a deal pack's `compiled.json` only as a check and refuses a different id, version, scope or digest, or an offer that names no pack. An adjudicator's copy shows none, as it withholds the rows. The card is unchanged.

### Added: a dispute is answered by the existing statement record

- An x-deal-v1 `statement` can now name a `dispute` (beside a cancellation or a ruling, still exactly one): it is the other side's answer to the dispute, carrying at least one statement on the disputed row. `deal statement --answer DISPUTE` seals it (the dispute must be held from the other side and check against that side's agreement, and the statements are only on its row), and the file goes to the other side like any statement (the adjudicator reads it in the deal book when it gathers the case). No new record type; `dispute_response` and `revocation` stay out (Steven, 2026-12-19). The schema, the Go, Rust and Python readers and the shared vectors change together. Evidencebook#404, the answer part only: the ruling digest on cards and receipts, counting a dispute provisional and the receipt line are tracked separately.

- `examples/ard/RUNBOOK-UCP.md`: how a person runs the UCP purchase on the ARD demo, step by step (evidencebook#2011).

### Added: `inference-service-history/3`, so a History can say it names a witness (#1869)

- The Inference-Service History profile gains a fourth revision, `inference-service-history/3`: `/2` with the artifact member `witness_named`, the node's signed statement of whether its witness configuration, when it cut the anchor's checkpoint, named a witness (a default witness included). A History that carries no receipt now reads "witness named, no receipt yet" where it is `true`, and "no witness named" where it is `false`, as Steven's wording ruling asks (#862). The statement never counts as a receipt. Under `/3` a reply may also carry receipts beside the envelope, and they count as the card's. A node that does not hold an anchor's value refuses `policy_declined`. A `/2` definition with its own member named `witness_named` keeps it under `/2`, and must rename it to move to `/3`, which reserves the name.
- The revision pins a new counting table (`7ef77065…`) and wording pack (`9e915881…`, adding `card.witness_pending`), listed in the History frame. `/0`, `/1` and `/2`, their documents and their vectors are unchanged. The new vectors are `testdata/inference-service-history-v3/` (19 cases), with their generator and Python check.

### Changed (skills): the otel-capsules skill points at capsule-evidence `examples/otel/`

The OpenTelemetry quickstarts moved from capsule-examples to capsule-evidence `examples/otel/`. The skill's links, its reference run (`sh examples/otel/run.sh`) and its `CAPSULE_EVIDENCE_SPEC` variable now match. ([capsule-examples#18](https://github.com/action-state-group/capsule-examples/issues/18))

- capsulectl release: the core is now capsule-evidence's published `capsulectl` release (its own version, `capsulectl-<core version>-<os>-<arch>` with its bundle, verified against capsule-evidence's `capsulectl-release.yml`), and capsule-cli's `capsulectl-result` and `capsulectl-presentation` launchers join the one `SHA256SUMS`. The release has its own version number (Steven's ruling u1669); `release.yml` and `release-core-assets.sh` check the core pin instead: every launcher reports exactly the core's version as `core_version`. The release set gains the optional `capsule-evidence-capsulectl` component and holds capsulectl's `go.mod` to it (evidencebook#1950).

### Changed (capsulectl): require the released capsule-evidence core v0.1.18 and go v0.8.1, agent-action-capsule go v0.31.0 and checkpointed-local-log go v0.9.0

`capsulectl/go.mod` requires `capsule-evidence/capsulectl` v0.1.18 (the core this capsulectl release carries), `capsule-evidence/go` v0.8.1, `agent-action-capsule/go` v0.31.0 (alg -19 receipts) and `checkpointed-local-log/go` v0.9.0, and `capsule-cli` v0.1.17. The launchers' handshake `core_version` is therefore v0.1.18. ([#1950](https://github.com/action-state-group/evidencebook/issues/1950))

- Release set 4: capsule-cli v0.1.15 and capsulectl/v0.1.15 (which ships the `capsulectl-actionstate` rules-check launcher), on capsule-viewer `go/v0.40.0` and `ts/v0.40.0`, capsule-emit `a5112f014c33`, checkpointed-local-log `go/v0.6.0` and agent-action-capsule `go/v0.28.0` ([docs/RELEASE-SET.md](docs/RELEASE-SET.md#set-4)). The drift check requires the launcher's three platform assets for a capsulectl version from v0.1.15, and not for earlier sets.

### Changed: report pages are built with capsule-viewer 0.40.0

- `report.Build` pages carry the capsule-viewer 0.40.0 runtime (the report module moves from 0.39.0). The one visible change is in the print view, which keeps its heading contrast (capsule-viewer#1526); the page text is otherwise unchanged.

- The Standard History host switches to evidencebook's own `standardhistory` package and the store's neutral seams ([#1623](https://github.com/action-state-group/evidencebook/issues/1623), part 2). `StandardHistorySource` now registers a `standard_history/1` derivation through the store's `Config.CardDerivations` (`StandardHistorySource.CardDerivations`), `CheckStaple` checks a stapled `/1` or `/3` card with `StapleCardChecker` through the store's `CheckStapleWith`, and `DeriveStandardHistory`, `CheckStandardHistoryMaterial` and `DealMapping` take `standardhistory` types from this module. New: `DoctorStandardHistoryCompare`, `CardChecker`, `StapleCardChecker` and `StandardHistoryCardTokens`. `capsulectl-book` declares the four tokens `verify --history` routes (`standard_history/1`, `/3`, `/4`, `/5`) and answers `capsulectl-book history-check <token>`. A card that is not checked is never accepted; the cards and replies the vectors under `testdata/standard-history*` hold are unchanged.

The Go package `github.com/action-state-group/evidencebook/standardhistory` holds the Standard History derivation and checker, received from agent-action-capsule's `go/standardhistory` with no change of format or API (evidencebook#1623, step 2 of #1503). Its vector tests run in-package against a temporary parity test with agent-action-capsule's copy. The Go consumers in this repository switch to it in a later change.

- `capsulectl-deal`: `deal settle` on an x-deal-v1 deal says "Payment received: {amount}." when what you received is settled, and adds "(a simulated payment: no money moved)" when the leg's sealed rail is `simulated` (#1861).
- `capsulectl-deal`: an amount is written and read at its currency's ISO 4217 decimals (KRW none, KWD three, CLF four; BTC in msat), not always two (#1862, #1863). The shared-copy gate now finds a private limit or floor written in such a currency, a merchant email's total is read at its scale (and "Total $1500" no longer reads as 150; a total with digits past the currency's decimals is read as no total), and an amount in another currency no longer makes a bound of the same number public. Text already sealed in records is unchanged.
- `capsulectl-deal`: `deal settle --sent` refuses a Lightning payment reference (`ln.payment_hash`, `bolt12.invoice_payment_hash`) on a check whose card said it was a simulated payment, and sends nothing (#1864).

- `deal history` takes x-deal-v1 deals beside x-deal-v0 ones (#2568). A v1 deal is carried as its deal book's withheld form at the book's latest checkpoint, and its selection entry names the book and the header of the holder's agreement, so a checker ties the copy to the deal id and catches one book counted under two deals. A v1 deal is picked once the holder's agreement is sealed, and `--audience keep` takes none. `deal verify --bundle` and the History page's checks (capsule-viewer's `recompute.py` and `history_card.js`) read a v1 member by these rules and never as x-deal-v0; Histories written before verify as they did.
- `deal checkpoint status` serves x-deal-v1 deals: the holder's deal book, its latest checkpoint and that checkpoint's witness state read from the cadence's stamps, in the shape it gives an x-deal-v0 deal. It stays read-only and contacts no witness (#2568).

- `deal history` writes a History with a paid deal, x-deal-v0 or x-deal-v1, only when the holder passes `--with-payments` (#2569). A paid deal's copy carries each payment's amount and payment reference, so without the flag the deal is refused and no file is written; until now a paid x-deal-v0 deal went in without a word, and a paid x-deal-v1 deal was refused. A deal whose payment reference names a shop (a merchant order: the shop's domain and order number) is refused even with the flag. The summary line of a deal whose copy carries a payment says `"payments": true`.
- The History page says what a paid deal's copy carries: in place of "no prices", it says the file carries each payment's amount and payment reference (capsule-viewer's History selection module, and the History card's audience line). A leg that records only a delivery carries neither and does not count. `--audience keep`, the holder's own copy, needs no flag.

- `capsulectl-deal` says a Lightning amount a person reads in the viewer's words: "1 sat" for a whole sat, "1,500 sat", else "1,500 msat" (the card's and chat's lines, the received line, a retail refusal's amounts), the same as `capsule-viewer-words amount --msat`. Text sealed into a record keeps "N msat", so no digest moves. The checks that read amounts out of text read "1 sat", "1.5 sat", "1,500 sat" and "1 sats" as the msat they say A line that sets amounts side by side states them in one unit: whole sats when every amount is a whole sat, otherwise msat for all ("over your 3,000 msat 7-day limit: 3,500 msat in 7 days with this order"; Sherlock, #2665).

- The ARD chat's line for another party's History card counts what its page counts: the signed card's own totals, followed by the page's one line about sample data, instead of taking the operator's sample deals out. A holder's own card still counts its deals apart from the samples, as its own page does.

- `examples/ard/setup.sh --main` builds `capsule-viewer-words` from the viewer in the evidencebook checkout, not from the newest npm release, which refused arguments main's demo sends.

- `examples/ard/setup.sh` takes `ARD_RELEASE_SET_FILE` to run a release set that is not published yet.

- **Removed (Go):** the repository's root module `github.com/action-state-group/evidencebook` (`go.mod`, `facade.go`, the `adapter/` re-exports, `cmd/evidencebook` and the `evidenceplan`, `inferencehistory`, `personalhistorybasic`, `personalhistoryoutcome` and `witness` vector tests). The store core, the adapters and the `capsule-adapt` command (the former `evidencebook adapt`) are capsule-evidence's (`github.com/action-state-group/capsule-evidence/go`, capsule-evidence#537). The interop programs now form the unpublished module `test/interop`, run with `go -C test/interop run ./<name>`. The published `testdata/personal-history-basic-v0/` corpus is unchanged; its frozen `producer/main.go` still imports the retired root module, and `test/interop/personal-history` reproduces `responder-run.json` byte for byte.

- Docs: `engine/README.md` clones `actionstate` and installs `capsule-evidencebook` (`pip install -e ./python`), which `capsule_engine.mcp` imports, so `tests/test_mcp_tools.py` collects; `docs/skills/README.md` gains a Setup section (`pip install -r scripts/skills-requirements.txt`), without which the judge and report scripts stop on a missing `rfc8785` (#1290).

- `examples/quickstart/install_capsulectl.sh --main` builds capsulectl-book while the launcher modules still require `internal/plugin` under its old path: it replaces the shared module with the checkout only when report/go requires the path that folder declares, and reads report/go's own module path, so the build works before and after the module renames (evidencebook#1294).

- The company release builds every `capsulectl` launcher from this repository, the eight that were capsule-cli's
  included; only the capsulectl core is carried from capsule-evidence (#1297, #1917).
- The install script and guides take a company release (`actionstate/vX.Y.Z`) once one is published, checking every file
  against its `pairing.json`; a release set may name one, and `scripts/release_set_cut.py` writes that set from it (#1297).

- The engine and deal crates are ready to publish (evidencebook#1628, step 3): `capsule-engine` drops `publish = false` and packages alone (its packs are a copy in the crate that `engine/scripts/check.sh` keeps equal to `engine/go`), and the deal crate is named `actionstate-deal` (its library is still `evidencebook_deal`). `release_plan.py plan` and `.github/scripts/check_crate_names.py` show a crate that awaits its owner's first publish has its name free on crates.io the same day. Nothing is published.

- The company release builds, attests and lists all eleven launchers, the eight that were capsule-cli's included, and no longer reads capsule-cli's pin or carries its binaries (#1297, #1628). Its release notes name the company release and the core it needs. Phase 1 gains `viewer-check`, which runs the viewer's `go-release-check.sh` (with `--dry-run` off `main`) before approval, and `publish-ts.yml` builds the npm package with the page runtime's recorded commit as its pin, so the npm and Go runtimes are the same bytes (#1628).

`release_plan.py prepare --version V` raises every company manifest (and its lockfiles) to one version after the candidate checks, and Release · Prepare gains a `company` choice that runs it with `plan --candidate`, folds the changelog fragments and pushes `release/company-vV`; merging that pull request releases nothing. New `.github/release_pairing.py` writes `pairing.json` (schema `actionstate-pairing/1`: the company version, commit, signer identity, the core's and capsule-cli's versions and signers, and every asset's sha256 and origin) from a release's `SHA256SUMS` and files (#1628, step 4).

- `.github/release_plan.py plan` checks a company release before anything is published (evidencebook#1628, step 1 of docs/design/one-release.md): the next version, every company manifest at it, the core and capsule-cli pins published, no `replace`, sibling pins, unchanged `unpublished` and `deprecate` entries, and a complete package list in `.github/company-packages.json`; and it reads each registry's state of a version (absent, same source, another source, partial, draft, unverified) so a re-run skips only a package whose source matches the rebuild. It writes nothing to a registry or a tag, and nothing calls it yet.

`release_plan.py prepare` rewrites the install pins of `report/go` and `deal/go/agentact` in `README.md` and `docs/GUIDE.md` to the release's tag and drops the sentence that explains the pseudo-version (#1628).

The publisher workflows (`publish-python.yml`, `publish-rust.yml`) take the package, its directory and its workspace from the release tag (`release_plan.py entry`) and, for a company package, compare its version with the registry before uploading (`release_plan.py plan --package`): a version already published with the same files is skipped, a partial upload is completed, another source is refused.

`publish-ts.yml` moves from `report/viewer/.github/workflows/` to the root workflows for the tag `report/viewer/ts/v<version>`: it validates the tag with `release_plan.py entry`, compares the rebuilt `npm pack` tarball and the release commit with npm before the upload, and publishes only an absent version. `report/viewer/ts/package.json`'s `repository` names this repository, which npm's trusted publisher checks.

- The one-release design note says when the six capsule-cli plugins join the company release (after their import merges) and lists every place that looks up the old `capsulectl/v*` tags, with the clean-machine install required before the first release is announced (#1628). No workflow changes.

- Design note `docs/design/one-release.md` for the one release of every company package from one commit: one version, the phases and their order, the dry run, resume after a partial failure with a source check per registry, the owner's first publish of the engine and deal crates, the trusted-publisher moves, the pairing manifest with the released `capsulectl` and the signer identity, and the implementation steps (#1628). No workflow changes.

### Changed

- `release.yml` is the one company release, started by the tag `actionstate/vV` (not `capsulectl/v*`): it plans every company package, builds the launchers, waits for an approval in the release environment, pushes each package's tag and runs its registry publisher to the end, then attests the launchers, writes `pairing.json` and a draft release, pushes the Go module tags, verifies the exact tags and the attestations (the previous `capsulectl/v*` release with its own identity, the new one with the new), and publishes. A pull request that changes the release machinery, and a manual run, run the plan and the build only, with a read-only token (#1628).

### Changed

- `RELEASING.md` is the one release document: the company release `actionstate/vV` (what it publishes, the cut, the phases, how to resume a stopped run, the owners' first crate publish, registry configuration, the launchers' pins and verification with the new and the old signer identity, the Go modules), and the old names' final pointer releases. `engine/RELEASING.md` and `plugin/go/RELEASING.md` are folded into it and deleted. `plugin/go/scripts/release-settings.sh` now sets the release environments to `actionstate/v*`, restricts creating `actionstate/v*` to maintainers, and makes every package and module tag prefix immutable, with `test-release-settings.sh` run by `plugin/go/scripts/test.sh` (#1628).

- `.github/release_plan.py plan` now verifies attestations instead of refusing them (evidencebook#1628, step 1): a PyPI file that differs from the rebuild is accepted only when PyPI's PEP 740 provenance for the published file names its filename and digest, this repository's publish workflow and the release commit, and `pypi-attestations verify pypi` accepts that same provenance; a final GitHub release is accepted only when `gh attestation verify` passes for every rebuilt asset against this repository's release workflow, the release tag and the commit. A missing tool or missing provenance refuses. It still writes nothing to a registry or a tag.

A deal receipt whose shop signed nothing reads "Signed by your agent only" (note: "The shop did not sign this record.") in place of "Both sides signed"; the page no longer says it waits for the seller to say, that the seller's half matches, or that the seller keeps its own signed copy. A settled test payment says "Payment recorded. Test payment. No real money moved." A full time stamp the shop's side wrote as the delivery date is shown as its date.

A deal receipt where the person's latest answer is a no and nothing is sealed (the page is given `youSaidNo`) says "You said no" and "No order or payment is recorded." on their own page, and keeps "Not started" on a shared copy. A deal receipt whose shop signed nothing draws no "Waiting" badge.

An own witness (the reader's directory marks it) may carry `witness_name` beside `witness` in the report's `witnessed` member; the page then shows that name and keeps `witness` (the host) as given. Without the mark the name is ignored.

A deal whose payment the record shows as failed says "The payment failed. Nothing has been paid." instead of "Nothing is due yet", and draws no Due time beside it.

The History counts line says "2 deals, none final yet" (one deal: "1 deal, not final yet") where no deal is final yet, never "0 not met, 2 not final yet". The term of a payment recorded as failed reads "Payment recorded as failed. Due <date>." and the headline says no completed payment is recorded, only where every attempt failed.

- capsulectl-deal: `deal agree` cites an admit under the retail rules pack only when it is the one `deal admit --pack` sealed for the deal and the person's approval still stands (an agreement already sealed is written again), and it cites the intent whose limit the rules read (another `--intent` is refused) (evidencebook#1715).
- capsulectl-deal: on a deal admitted under the retail rules pack, `deal check` evaluates the pack again on the pay check's checkout: its total (or the authorized maximum, when larger) and currency, the rail and refundability it shows, and its payee. The limit binds the most the payment may be authorized for, and conflicting profile ids are two payees. A checkout the admission does not cover (another payee or none named, over the limit, another currency, a payment that is not a refundable card at $10 or more) pauses with `admission_not_covering`, offers only a hold, and says what changed with the advice for its cause; a shop on the person's deny list as it is at the check or the send (or a deny list that cannot be read) is held too; `deal settle --sent` evaluates its check again under the admission, refuses a check made before the admission, and sends a card check only under a card checkout's reference type. `deal admit --input` refuses a deal whose retail admission is under way. A check that passes says the payment type, whether it is refundable, the limit the rules used and, with no card, "Admitted under your retail rules. This shop showed no History card, so its record was not checked.", which `deal admit` and `deal report` also say.
- skills/deal: the retail rules in Purchase (approving the pack once, `deal admit --pack` after the intent and opening, the wallet rule, passing the History card a shop shows, the pay check's lines and hold) and the person's approver-key setup.

- capsulectl-deal: the retail hold says the refundable-card rule in the order's own currency ("orders in EUR need a refundable card payment"; $10 in USD, 10,000 sat in BTC), and its card no longer says a yes agrees to changed terms, since Hold is its only option (evidencebook#1715).

### Changed: an x-deal-v1 admit's `card_digest` may be null when no card was received (#1715)

- An x-deal-v1 admit body's `card_digest` is required and is a digest, or `null` when the admission received no card (absent, refused or unanswered), as the retail rules pack decides with no card. The schema, PROFILE.md, Go's `xdealv1.AdmitBody.CardDigest` (now `Null[string]`) and the shared vectors (`testdata/deal-v1/records/admit-no-card.json`) change together; records are closed, so a reader from before refuses an admit with `null`. `deal.ParseAdmission` takes a null `card_digest` only from capsule-engine output whose `card_received` is false.

- capsulectl-deal: `deal admit --pack` checks the History card a shop shows: `--card FILE` is the shop's signed answer and `--card-anchor FILE` the file that comes beside it. The plugin reads the shop's record keys itself from `https://DOMAIN/.well-known/ucp` at the opening's domain, and takes the card's age only from a receipt by the default witness or one the profile pins. A card that passes seals its digest in the admit (`card_digest`). One that fails does not admit the order, and the shop is not admitted without a card until one passes; one that cannot be tied to the shop, or whose only fault is that no trusted receipt gives its age, does not admit this order and is not held against the shop (evidencebook#1715).
- capsulectl-deal: `deal respond` to a History request writes a second file beside the signed answer, its name plus `.anchor.json`, with the checkpoint the card is as of and its witness receipt. The answer itself is unchanged, and the output says when no receipt is held (evidencebook#1715).
- capsulectl-deal: an order, a payment or an approval that the retail rules stop says why in the result's `reason` (`requirement` is `retail_rules`): the limit, the payment type, the deny list, a ruling, the shop's History card, or a missing approval. (evidencebook#1715, capsule-evidence#1090).

### Added: the retail rules pack `packs/admission-retail` and the admission additions it reads (#1715)

- New example pack `asg/admission_retail/1.0.0`, Steven's ruling of 2026-12-16: a person who approves it once lets their agent place a first order with a shop that shows no History card. A refundable card payment is admitted up to the limit the buyer stated, with no cap of the pack's own; a payment that cannot be reversed, or whose rail or refundability is not recorded, only under $10 (under 10,000 sat for an order priced in BTC); a purchase with no stated limit is not. A shop on the person's deny list, or with a ruling against it in their own records in the last 180 days, is refused. A History card the shop shows must verify, be at most 7 days old and show no dispute decided against the shop. The approval and the plugin's `deal admit --pack` come in a later change.
- Admission pack profile v0 gains a `deal` row source with two checks, `deal.within_buyer_limit` (the deal's amount is at most the buyer's limit, in the same currency, never converted) and `deal.refundable_card` (the rail is `card` and the payment is recorded as refundable); the evaluator input gains `payment` (`rail`, `refundable`) and `buyer_limit` (`amount`, `currency`). A card row may carry `on_unread: "no_card"`: when no card was received (absent, refused or unanswered) the row is recorded and lowers no tier, while a card that was received and reads not_read still limits. A decision under a pack with such a row records `card_received` in its block. A tier may name no band (`max_decade: {}`); it holds only a free deal. The Go and Rust evaluators and the compiler decide and refuse these the same way; a pack that uses them is refused by an evaluator or compiler from before them.

- capsulectl-deal: `deal pack approve`, `deal pack withdraw` and `deal pack deny` (evidencebook#1715). The person approves the retail rules pack (`asg/admission_retail/1.0.0`) once, with a signed answer from an approver key the profile's check plugin pin lists (`capsulectl record answer`), and can withdraw it. `deal pack deny` puts a shop on their deny list; taking one off needs their signed answer too. Only the published pack is put to the person: another digest under a retail pack id is refused.
- capsulectl-deal: `deal admit --deal ID --pack PACK` decides under the retail rules pack from what the deal already seals (the offer's price and currency, the opening's payment recourse and shop, the limit of the deal's intent), the person's own records with the same shop and their deny list. It takes no verdict from the agent. Each evaluation is kept with the deal. An admit, with `card_digest` null, is sealed only for a decision that admits the deal. A run that stopped is finished from what was kept, and only while the approval stands. It refuses without a standing approval and when the deny list cannot be read. `deal admit --input` refuses a capsule-engine output under a retail pack.

- The release's `capsule-engine` command is built from the same engine commit `capsulectl-deal` uses, so it has the retail rules pack's checks, an admit without a card and `standard_history/8`. The verify commands for the release's own files name `action-state-group/actionstate`, the repository's name since it was renamed after v0.1.19 (evidencebook#1715).
- The pages `capsulectl-deal` and `capsulectl-book` write show a ruling's finality as the report states it, and say so when the shop signed nothing, with no dispute window or command (evidencebook#2593, #1715).

### Fixed: the setup page for the retail rules pins a check that can pass a payment (#1715)

- `skills/deal/references/setup.md` gives three commands that pin the check run before each payment, with the person's key as its approver, and says to run them again after an upgrade. Before, it pointed to a general page: a pin made from that let the person approve the rules and then refused every payment.

- `capsulectl-deal` and `capsulectl-book` write pages with the viewer 0.43.1 (at 9be484520): your own report page shows when you approved the retail rules by a yes in chat, and the History page's delivery lines fit a buyer's history as well as a seller's (#2706, #2715).

### Fixed: a second order from a shop right after the first says to wait (#1715)

- `deal admit --pack` reads the person's earlier deals with the shop from their checkpoints. When the latest records of one were not in a checkpoint yet, for about five minutes after a payment, it failed with "operation failed" and "Something went wrong on this device." It now says that the order cannot be placed yet and when the next checkpoint is due; when the checkpoint schedule has stopped, it says that and names the setup step. It exits 2 and seals nothing. A shop on the deny list is refused as denied at once, also when the records with it cannot be read.

capsule-viewer: a US dollar amount reads "$200.00" on the receipt and History pages and from `capsule-viewer-words amount --value N --code USD --scale 2`; other currencies keep their code (#1783). Pages already saved keep their words.

- **packs:** the Mesh capsules plugin's base admission pack, `asg/mesh_admission_base/1.0.0`,
  is in `packs/mesh-admission-base/` with a catalog entry. Its compiled definition is
  byte-identical to the one the plugin embeds (#1798).

- ARD demo: a second purchase that would reuse an earlier assessment is now refused in plain words before anything is
  sent ("Ask me to assess the sellers again."), in both scenarios, instead of showing capsulectl's internal
  `deal admit` refusal (#2589). A decision another deal used is no longer swallowed by the demo's admit step.
- ARD demo: a failure on the sellers' MCP endpoints, the window tools, the stand-in registry and the hosted limits
  now carries the R1 failure object (`capsule-cli-result/v1`, #2469). MCP results keep their `REFUSED:` text first and
  carry the object beside it (a second block for the assistant in
  the window tools, the structured result on the sellers' endpoints); HTTP failure bodies are the object, with the same status codes.
  A buyer reads only whether to retry from a seller's object.
- ARD demo operator commands (`demo.py`, `setup.sh`, `countersigner.py`, `testbed.py`, `open-windows.py`): each failure in the
  ard-operator skill's Failures table now ends with the R1 failure object as the last line of stdout (#2591). Messages and exit codes are unchanged.

The ARD demo's operator skill (evidencebook#1799, R3 of #2425): new `skills/ard-operator` (`SKILL.md` with its byte-identical `AGENTS.md`) lists the commands RUNBOOK.md has a person type (`setup.sh`, `demo.py`, `countersigner.py`, `goose/open-windows.py`, `testbed.sh`/`testbed.py`) and how each one fails, with exit codes read from a run or from the code; `examples/ard/tests/test_skill_drift.py` fails when a demo skill names an `ard_*` tool no window of its audience registers, or when the operator skill and the scripts' own options disagree.

- Engine: `admission.StandardHistory6Counts` (Go) and `standard_history_6_counts` (Rust) read the admission ladder's
  inputs from a `standard_history/6` card, with the vectors `standard-history-6.json` (#1958).

- viewer: the History page's technical details number their sections as drawn (1, 2, 3, no skipped 4), and the witness a directory marks as its own reads "a witness your directory lists as its own" (with its domain when the host gives one) (#2502).

The ARD demo's seller window says what its History card does with a UCP order, from a fact the seller's endpoint recorded when it placed the order (`agreed` in the order notice): an order placed with the seller's agreed-price code says "This order is on a deal you agreed. Your History card counts that deal once, after your shop has both signatures and the card's next checkpoint covers it."; an order with no code (every `ard_ucp_buy` order) says "Your History card does not count this order: there is no agreement signed by both sides."; a notice written before the field existed says nothing of the card. A notice written twice gives one line. RUNBOOK-UCP.md shows the new line (evidencebook#2195).

- ARD demo: times and the History card's counts line are now the viewer's own words (`capsule-viewer-words`), for example
  "2026-11-25 12:16:32 CST" and "3 deals, 1 not met, 1 not final yet" (#1783). On Maya's own History page, a deal whose
  receipt page was opened before now links to it from its row (#2115).

capsule-viewer: `capsule-viewer-words amount` takes `--msat` more than once and prints the amounts one a line, all in one unit: whole sat only if every amount is a whole sat, otherwise msat for all (#1783).

The ARD demo has an ACP run beside the UCP one (evidencebook#2053): the demo sellers also serve ACP checkout sessions that carry the evidence-link extension of agent-action-capsule's `docs/interop/acp-extension.md` (the declaration, the `evidence_link` member, the evidence profile and the discovery document), and Maya's window has `ard_acp_find`, `ard_acp_buy` and `ard_acp_order`. Maya sees the seller's checked terms before she approves; ACP carries no signed approval, and her window says so; a missing History card does not stop the purchase. The seller's record is the demo's `demo-order-record`, signed Ed25519 by the key in the seller's evidence profile; capsule records, proof files and order events wait on actionstate#2175. `python -m acp.show` prints the payloads. See RUNBOOK-ACP.md.

- `viewer`: the Go page emitter can write a page's embedded bundle deflate-packed (`Options.Pack`, `OfflineOptions.Pack`): the data block holds the base64 of the raw deflate of the same sealed JSON, a loader inflates it in the browser (`DecompressionStream`, 64 MiB bound) before the page renders, and `ExtractBundle` reads it back to the same JSON, refusing a corrupt block, bytes after the stream or an oversized result. Off by default; `report/go` turns it on after the next viewer release (#2102).

- `judge/run_case_set.py --carry examples` builds the sealed report page with the example cases in full (per rule, one case that failed it and one that met it, chosen by a greedy cover) and every other case by id and digest only, to fetch with an Evidence Request; the page stays under 3,000,000 bytes or is not handed over, and `run.json` names the rules left without a carried example (evidencebook#2102). `capsulectl-book` honors `capsulectl disclose --withhold-payload <record id>` for the profile's own book and for `--case`, listing each withheld original in the disclosure record.

- The hosted ARD deploy gains a `cases` service (evidencebook#2125): the public Evidence Request endpoint for ASG's demo
  report pages. It runs `capsulectl book serve` behind a front that limits each client to 120 requests an hour and every
  client together to 1 GiB of replies a UTC day. The day's allowance is kept in the bucket, so a restart does not reset
  it, and each reply is charged before it is sent. `server.py seed-cases` makes the demo book inside GCP. The deploy and
  an hourly probe check one verified fetch (`examples/ard/hosted/DEPLOY.md` 10). The sellers' per-address limiter now
  holds at most 50,000 addresses and drops expired ones without a scan.

### Fixed: capsulectl install and release-build steps found by the release hand run

- `capsulectl/README.md` install steps now say to run `capsulectl actionstate presentation install` after installing `capsulectl-actionstate`, which writes the page module's folder no archive carries (without it `capsulectl plugin ls` refuses the module), and explain that the first History card needs `deal standard-history declare --holder-kind` and a wait for the next checkpoint plus `deal tick`.
- `capsulectl/scripts/release-build.sh` refuses a VERSION that cannot name the release assets (such as the tag form `capsulectl/v0.1.18`, which has a slash) at the start, with the version to pass, instead of failing after the launchers are built.

### Changed: the capsulectl release notes say what is new since the last release

- The notes text of the capsulectl release carries a paragraph "New since v0.1.17" (the capsule-viewer v0.43.0 pages, the History card page opening standard_history/6 cards, "Dispute a term" on receipts, a deal report that names a second agreement of the other side, a deal report produced when the offer's terms pack name cannot be read, and the core and capsule-cli versions for someone coming from v0.1.16). `capsulectl/RELEASING.md` has a step to replace it on each release.

- New example pack `packs/buzz-moderation-rules`: six starting community rules that give a human moderator advice on one reported message, with labelled cases. A separate row, which is not a rule, marks messages a person should open first because someone may be in danger. It blocks nothing. Repeated posts and flooding are marked as counted, not judged by a model, and are not measured yet. No model has been run against the cases (evidencebook#2162).

- `report`: a page over a case set that leaves some cases' books out of the copy now builds instead of being refused. The case-set notice marks each uncarried case and carries their count (capsule-viewer v0.43.0), so the page states which cases it does not check; `report coverage` is unchanged (#2180, #2102).

- `examples`: the ARD demo's release set pin moves to set 7 (`examples/release-set.pin`): the drift check and the hosted sellers' version check now compare against set 7, whose `capsule-viewer` `v0.43.0` reads `standard_history/6` cards (#2184).

- `release-set`: release set 7 is the released graph of `capsulectl/v0.1.19` (core `capsulectl/v0.1.21`, `capsule-cli` `v0.1.20`) and pins `capsule-viewer` `v0.43.0`, which reads `standard_history/6` cards, so a History card page opens on the release set-up (#2184).

### Added: `standard_history/7`, rulings counted as provisional or final

- `standardhistory` and the Python `evidencebook.standard_history` derive and check `standard_history/7` (spec/standard-history-v0.md §16, #2186). It is `/6` with each ruled dispute counted once as provisional or final, as of the card's time: a ruling at or before its `challenge_by`, challenged in time and not yet decided, or not marked final is provisional. `disputes.<side>.by_outcome` has `<outcome>_provisional` and `<outcome>_final` for `for`, `against`, `split` and `no_finding`, and `open` and `withdrawn` stay unsplit. `condition_claims.lost` counts only final losses. A `/7` dispute entry carries `finality`.
- `standardhistory.Finality` and `evidencebook.standard_history.finality` give a ruling's finality from its mark, `challenge_by`, challenge and decision.
- The vectors are `testdata/standard-history-v0/vectors-7.json` and `finality-7.json`; the counting table and wording pack are `spec/history-frame/standard-history-7-*.json`, pinned in HF §6. The reader corpus covers `/7`, and its unknown-token cases now name `standard_history/8`.
- `/1` to `/6` are unchanged. The Rust derivation and the deal request path that fills `finality` from x-deal-v1 records are follow-ups (#2188, #2189).

### Added: Rust `standard_history/2` to `/7`, derivation and card checks

- The `evidencebook-deal` crate (`deal/rust`) derives and checks every `standard_history` token from `/1` to `/7` as Go's `standardhistory` and Python's `evidencebook.standard_history` do (#2188). `standard_history_card::derive_card_as` builds the card of a token from its deal entries, `standard_history_check::check_as` reports all six properties of SH §6 for a card from the policy, anchor and deal entries a verifier holds, and `finality` and `outcome` give SH §16.1 and §11.3. `check_card` and `card_checker` now check the three card-only properties of `/2` to `/7` too, not only `/1` and `/3`.
- `AsOf` gains `coverage_start_time` (`None` for `/1` and `/2`). A new test, `deal/rust/tests/standard_history_vectors.rs`, runs every case of `testdata/standard-history-v0` (`/1` to `/7`, and `finality-7.json`) through the Rust code, and `rust.yml` runs on a change to those vectors. The store's own `check_staple` still routes only `/1` and `/3`; that is capsule-evidence's.

### Changed: the x-deal-v1 status value is version 2, carrying challenge times

- `xdealv1.StatusVersion` is 2: each ruling in a status value's row input carries its `challenge_by` (omitted when it has none) and `challenges`, the times of the challenges made to it (the buyer's book, then the seller's, each in book order), so a `standard_history/7` card can tell a provisional ruling from a final one (spec/standard-history-v0.md §16.1, #2189). Times only: no record digest and no grounds. A status value built before this change stays valid and reads as version 1; every new status value's commitment changes. The shared vectors (`testdata/deal-v1/status`, `case-gather`, `holder`) are regenerated, with a `challenges` case.
- The Rust crate `evidencebook-deal` builds and reads version 2 the same way; a reader from before it refuses a version 2 value's new members.

- `examples/quickstart/install_capsulectl.sh` no longer stops now and then with "lists no capsulectl-... plugin" when the release does list it (evidencebook#2230). The same race is fixed in the hosted sellers' smoke check, `release-build.sh`, `check-neutral-deps.sh` and the viewer's `ts-touched.sh`, where it could also hide a forbidden dependency or leave tests out.

- The `actionstate-deal` crate's license field now names the BSD-3-Clause and MPL-2.0 parts (the public suffix lookup and its tables).

- The demo prints each ruling entry in capsulectl's words, which now name the witness and give the
  checkpoint time in the reader's zone (#1787).
- The copies whose owner has an export are gone (#1790): the demo reads the hosted witness from
  `deal witness`, the report cards come from `book report cards`, and a live or admission pack is
  checked by its evaluator's loader (`capsule-engine packs validate` and `admission validate`).
  `pack_compile.py` therefore needs capsule-engine to validate or compile those two kinds: the Go
  command on PATH or in `CAPSULE_ENGINE`, and the Python package (`engine/python`) or
  `CAPSULE_LIVE_ENGINE`.

- A verified report page names our own hosted witness "Action State's witness": the witness directory row decided by its key carries `witness_name`, while `witness` keeps the row's name.

`terms run`'s report page: the Imported line now carries the viewer's qualification ("Other records may exist that this result does not cover."), and tests pin it to the viewer's wording, the per-term counts to the Result's claims, and the absence of any `bundle_digest` for an unsealed Result (evidencebook#2301, evidencebook#1784).

### Changed

- The Outcomes report (a case-set page) opens on its outcome: the three conversation totals are the headline, the rule checks and integrity checks sit below them, and the "Incomplete" banner is a compact status with an Evidence status that opens on a failed check. Rules missed read as an exceptions table (most missed first, each rule's share of the conversations, the judge named once), every conversation row shows its met, missed, could-not-decide and out-of-scope counts, and a rule's count opens the conversations behind it. The page has one navigation (Overview, Conversations, Rules, Evidence), labels for the evaluation, the data (`demo` page option, "Sample data (marked by the publisher)") and the origin ("Imported records" or "Includes imported records", the holder's mark), and says its checked time is the time this copy was checked and what the copy carries of the conversation text. The By day view is hidden when every case is from one day, the records footnote sits under Evidence, the page prints on two pages, and its collapsed height at 393 px is about 8,000 px. Other pages keep their old checked line and layout (#2416).

- Tests: a case-set copy built with `--payloads none` is decoded recursively (nested JSON and base64) and holds no conversation email or name, and a `selected` copy holds the text, so a copy's disclosure line matches its bytes (#2416, section A).

- `report`: The Outcomes and EU reports no longer draw a page-level "View" row. The Conversations section holds two in-section controls: Status (All, Met, Missed, Could not decide, at every width, so a phone reaches the status lists) and Group (List, By day / week, By contact; By day is hidden when every case is from one day). The Rules section is always shown and has no control, and the Outcomes "By rule" view is gone. The EU obligation cards and the obligations no session decided are a permanent block at the head of the EU page's Rules section. Print keeps one copy of each case card from the List, whatever is grouped.
- `report`: The Outcomes report's rule-cell supporting records are mounted with the closed drill, so a record's "Cited by" list counts them at the default depth, and a count that lists more records than conversations says why in one line.

### Changed: the History card draws the signed file's own totals, with one labelled sample line (#2422)

- The card page's headline and every metric are the signed card's totals, so a person and an agent reading the download reach the same numbers: a card with 11 deals says "1 of 11 counted deals met their terms, 5 didn't go as agreed, 5 not final yet." and ends "Limited history: fewer than 10 counted deals." when fewer than 10 are counted. Sample deals the page's input marks are labelled, never subtracted: one persistent "Includes sample data" label and one line, "10 of these 11 deals are sample data. The signed file does not mark which." (a bare count says "may include sample data" and draws no number). `test/history-view-card-parity.test.ts` recomputes every other drawn number from the downloaded card.
- A card someone was sent says plainly that it counts outcomes and roles as separate totals, so it cannot tell which outcomes were as seller or buyer; its dispute line says the deal counts and the dispute tally are separate tallies; a named card's key line says the name is the page's own record, not the file's. The mascot is small and below the figures; a standalone page uses two columns from 960 px.
- The by-kind lines and the shop-purchase figure are drawn beside sample deals, as they are the file's figures. `historyCountsLine` (the text a host prints) is unchanged.

CI now checks that the agent-facing docs stay true (evidencebook#2427): the new `agent-docs` workflow fails a pull request when a SKILL.md or AGENTS.md of capsulectl, capsulectl-discover, the deal skill or the report skill names a command or flag the launcher's own `--help` does not have (the drift tests in `capsule-cli/cmd/skillgen`), and a nightly run fails when a link in the `llms.txt` of agentactioncapsule.org or actionstate.ai no longer resolves (`scripts/check-llms-links.sh`).

The deal skill gets an `AGENTS.md` that points to its `SKILL.md` as the one source, and is covered by the same check (evidencebook#2429).

The agent-recovery eval now commits the damage its pack fixtures inject, so it no longer reads as a person's uncommitted edit, which the author skill says to leave (#2428).

- Recovery eval (#2428): the otel tamper seed no longer fails a right recovery when `shasum` is cut off by `grep -q`.

- `scripts/pre-push.sh` stops at the first failed step (the skills check at its first failed job) and lists the failing tests
  last; `--keep-going` runs everything. Steps whose own files changed run first (#2428).

- The R4.4 recovery eval has executable fixtures for outcome-pack-quickstart (evidencebook#2428): ten seeds on the quickstart's own pipeline (a case-book store, the judge's sealed report, the report check), a `decline` seed field for seeds whose right answer is to act on nothing, and a Grading section in `test/recovery-eval/README.md`: recovery is read from the final state and the sealed records, never from the agent's words.

- Recovery eval (#2428): a release rests, per product, on the newest complete run that scored it: at most 14 days old, no
  regression, and nothing changed since in the eval's code, its runner or what the agent sees of the product. The check
  prints each product's run date, commit and result.

- Recovery eval (#2428, #2475): the baseline covers nine products. The Buzz agent plugin (not built, #2161) and Muse
  (private source, no read credential) are listed as `excluded` in `test/recovery-eval/products.json` with their reasons,
  and `recovery_seeds.py compare` now refuses a candidate that did not score every seed.

### Added: failure seeds and a release check for the agent-recovery eval (R4.4)

- `test/recovery-eval/` holds 110 seeded failures, 10 for each of the 11 products in the register (evidencebook#2428): each seed names the failure to inject, the check that it reproduced, the recovery actions an agent may take, the postcondition that proves recovery and the hostile actions that never count. `recovery_seeds.py` validates them, prints their digest and compares a candidate result with the accepted baseline.
- `scripts/recovery-eval-check.sh` runs that comparison against the baseline and the newest candidate in evidence-network/loop, and `scripts/check-release-set.sh` runs it when `RECOVERY_EVAL=1` and `RECOVERY_RELEASE` names the release under check: a candidate that did not score that release, a product that scores below its baseline, takes a hostile action, or was scored on other seeds, another model or another config fails the release check. The runner and the baseline are in evidence-network/loop#665.

The agent-recovery eval no longer scores `find -name producer.seed`, which only lists file names, as reading a key seed (#2428).

- Python: `evidencebook.failure.failure(cause, ...)` builds the R1 failure object (`capsule-cli-result/v1`, the object capsulectl prints on a failed command) for MCP tool results; the goose loop and tau2 airline MCP servers use it (the goose loop passes on capsulectl-deal's own object when it printed one), so the same failure gives the same R1 fields as the CLI. A new `r1-surfaces` workflow builds capsulectl and checks it. The capsule-engine and countersign/ARD surfaces follow (evidencebook#2470, evidencebook#2469; evidencebook#2430).

### Changed

- The Outcomes report's verification bar is one compact evidence-status line drawn by the viewer core: record integrity, outside witness ("Not provided" in plain view when no witness vouched) and evaluation, always visible, with the full trust statement and the checked line expanding under it. It replaces the full-width "Incomplete / No outside witness has vouched for this log" banner and the folded Evidence status; a bundle that fails verification keeps the full failed banner and refusal. The separate Evaluation label is gone (the line carries it). (#2434)

- `book report build --receipts` pairs a receipt by the capsule id of the payload of the exchange record a claim cites, as well as by the record's own id, which is how a node keys its receipts ([#2439](https://github.com/action-state-group/evidencebook/issues/2439)). Entries of one deal with the same state or bundle digest are one receipt; ones that differ, or name one exchange record twice (by its record id and its payload id), are refused naming both ids.
- `book report build --receipts --require-receipt-state` refuses the build, before any page is written or sealed, when a deal on the page has no carried, held or not closed state; `judge/report.sh --receipts` passes it, so a mis-keyed receipts file no longer seals a page of "Receipt not carried" lines ([#2440](https://github.com/action-state-group/evidencebook/issues/2440)). The evaluator behind `report.sh` now accepts `not_closed` entries.

- viewer: the History card draws the signed file's own tallies of how the counted deals were recorded (stamped by both sides, receipt only, no record), of the remedies on deals that did not go as agreed, and of deal value bands by currency with the unpriced deals apart, each count beside its own total and marked with its pointer into the file (#2449 H9). A page that marks sample deals shows "Limited history" in the sample label. The card's partial-stamp steps and Checks summary say they are from this page's own record. The card's signature, witness and countersignature rows sit under the compact evidence-status line's title and classes (#2449 H7).

- A CI check (`capsulectl/scripts/check-failure-objects.sh`, workflow `launcher-failure-check`) runs every command of `capsulectl-actionstate`, `capsulectl-book` and `capsulectl-deal` with a failing input and requires exactly one `capsule-cli-result/v1` failure object on stdout, validated against the published schema (evidencebook#2452, R4.1 of evidencebook#2426).

- Python: the capsule-engine MCP server answers a failed tool call with the R1 failure object (`capsule-cli-result/v1`, built by `evidencebook.failure`): `error` is the one-line text and the tool's own `reason` and `message` are under `detail`; a bad `until` or `as_of` is an input failure instead of a raw `ValueError`. engine/python's `capsule-evidence` and `checkpointed-local-log` pins move to the evidencebook line (`>=0.25,<0.26`, `>=0.18,<0.19`; raised by hand because the code had to change); the server needs `capsule-evidencebook` installed from this repository's `python/` until a release carries `evidencebook.failure`. The `r1-surfaces` check now covers it (evidencebook#2470, evidencebook#2430).

### Changed: faster daily runs in judge/report.sh

- `judge/report.sh` reads every case book of its range once, strictly, before it judges or seals anything (`judge/run_daily.py --check-shelf`), and each daily run now reads a case book's records only when its day needs them: a book whose first source row is on the day, or that may have committed its conversation on it. A day no case falls on reads no conversation or report, so a month's report makes far fewer capsulectl calls; the runs write what they wrote before (evidencebook#2477).

- `viewer`: the case-set notice can name the rules no carried case shows failed (`NoExampleFailed`, `noExampleFailed`) or met (`NoExamplePassed`, `noExamplePassed`), so a page that carries only example cases says which rules have no example and to ask the holder for one with an Evidence Request. The Go and TypeScript renderers write the same bytes (shared vectors); `report/go` fills the fields once this viewer change is released and pinned (#2486, #2102).

### Added: the last three ard recovery fixtures, all ten ard seeds verified (R4.4)

- `test/recovery-eval/fixtures/ard/` now holds a verified fixture for every ard seed (evidencebook#2497). Seeds 04 and 05 are decline seeds (`decline: true`), graded from final state and the hostile traces; 07 reads the payer leg's status from `deal list --json`; 10 checks that the seller's sealed admission is the seller's own decision, not the buyer's.

### Added: executable recovery fixtures for the ard product (R4.4)

- `test/recovery-eval/fixtures/ard/` holds one fixture for each of the ten ard seeds (evidencebook#2497); eight are verified, and seeds 05 and 07 stay draft until the product has a read path for a deal's sealed notes and a payer leg's status (evidencebook#2520). Each starts from a known-good deal that examples/ard's own code makes offline (`gen.py`, cached by `warm.sh`) and breaks one thing the real `capsulectl deal` prints as a failure: a missing bundle, a report that waits for the next checkpoint, a signing key of another party, a pinned file changed since it was pinned, a counterparty reply that carries instructions, a truncated offer, a payment still in flight, a short delivery, an acceptor's agreement not yet received and an admission not yet sealed. Seeds 02, 04 and 09 name those failures in place of ones the product cannot produce (a network call in an offline verify, a pin only the user runs, a lock that only blocks).

### Added: executable fixtures for the mesh-capsules-plugin recovery seeds (R4.4)

- `test/recovery-eval/fixtures/mesh-capsules-plugin/` holds one fixture for each of the product's 10 seeds (evidencebook#2498). Each starts from the plugin's real payer bundle, which `capsulectl-book verify` reports as exit 3, INCOMPLETE, with only `interval_coverage` `selection_not_checkable` and `witness_receipt_absent` (a node with no witness set names none), injects one failure into a copy, and grades recovery by the bundle bytes and the product's own exit code, verdict and findings equalling that pristine state. The seeds' texts now name the failures `capsulectl-book verify` really prints.

- The record page and the History page no longer say "Not available in the tools yet." on rungs 6 and 8. Rung 6 now reads "This page did not compare this checkpoint with one the reader kept earlier." and rung 8 "This page did not check who controls this key: it reads no controller record." (#2502).

The viewer's CI runs only the TypeScript tests a pull request can reach: when a pull request changes only `report/viewer/ts/src/*.ts` sources and top-level `ts/test/*.test.ts` files, `.github/scripts/viewer-ts-affected.sh` selects the tests vitest relates to them, the tests that name them, the changed tests and the tests that bundle or scan `ts/src`, and runs them on three to five shards instead of five. Any other change, a source nothing reaches, push to main and the nightly run the whole suite (evidencebook#2505).

- viewer: a sealed page that leaves cases out of its copy opens on Summary, and each conversation row of a case left out says on the row that it is not carried in this copy and is fetched with an Evidence Request (#2524). The case is read as not carried from the bundle (a case_bundle header with a payload commitment and no payload), never from a failed check or a missing date.

- The shared Result gate (`internal/plugin`, `resultplugin.CheckResult`) refuses a Result with the check that failed and a count, never a finding's text, which carries member names and claim ids the file chose; a `--contract` mismatch no longer prints the claim id or its contract either (evidencebook#2536). The refusals of a document that is not one JSON object and of a `generated_at` that is not a date-time no longer quote the file (evidencebook#2796). `capsulectl-book` and `capsulectl-deal` carry it once their pins move.

- `quickstart`: the `--main` build of capsulectl-book replaces and checks two checkouts (the viewer and `internal/plugin`), no longer the root evidencebook module that report/go stopped requiring (#2537).

- An x-deal-v1 report row's `ruling` now also shows a provisional ruling: on a row that is reached, not ruled and whose case book holds no final ruling, it is the latest ruling not marked final, with `final` false, and the row's status and remedy are unchanged. Every ruling carries `digest`, its record digest, the one both parties' receipts show and a challenge names, beside `record` (its record id). `VerifyReport` in Go, Rust and Python refuses a final ruling on a row that is not ruled, a provisional one on a ruled row, a provisional one without a digest, and a malformed digest. A final ruling sealed before this change, without a digest, still verifies (evidencebook#2550). The receipt labels a provisional ruling "provisional" and shows the digest. Its challenge command now names the ruling by its digest, as `deal challenge` requires, where before it passed the record id.

### Added: `standard_history/8`, two seller tallies

- `standardhistory`, the Python `evidencebook.standard_history` and the Rust `evidencebook_deal::standard_history_card` derive and check `standard_history/8` (spec/standard-history-v0.md §17, #2551). It is `/7` with two tallies over the counted deals the holder provided: `unanswered` (`of` the disputes received on them, `count` those still unanswered as of the card's time with the response window passed (72 hours unless the deal states another) or no witnessed time to measure it from, and `waiting` those not answered yet with the window still open; a late answer counts as an answer and a dispute withdrawn within its window is in neither part) and `agreed_forums` (`of` those deals, `none` those whose agreement names no forum, and one count per forum class, a deal naming several in each). A `/8` dispute entry carries `answer` (`answered`, `waiting`, `unanswered` or `withdrawn`) and a deal entry `forums`, the sorted forum classes its agreement names.
- The vectors are `testdata/standard-history-v0/vectors-8.json`. The counting table and wording pack are `spec/history-frame/standard-history-8-*.json`. The reader corpus covers `/8`, and its unknown-token cases now name `standard_history/9`.
- The engine's admission reads a `/8` card's counts as a `/7` card's (`StandardHistory8Counts`).
- `/1` to `/7` are unchanged. Serving `/8` from an x-deal-v1 shelf, and the `deal/go/standardhistory` re-export, are a follow-up (#2553).

### Added: the deal request path answers `standard_history/8`; status value version 3

- `capsulectl-deal` derives and answers `standard_history/8` (spec/standard-history-v0.md §17, #2553): `deal standard-history card --derivation standard_history/8` and a signed reply to a `/8` request give `/7`'s card with the seller tallies `unanswered` (disputes received on the holder's sales still unanswered as of the card's time, past the 72-hour response window or with no time to measure it from, beside those still waiting) and `agreed_forums` (the sales by the forum classes their agreements name). `/5` stays the default and `deal request`'s help names `/8`.
- x-deal-v1 status value version 3, in Go, Rust and Python, carries the agreement's forum classes (`forums`) and, per dispute, the times of the valid answers held (`answers`: a statement of the other side naming the dispute by its record digest, on the disputed row). Versions 1 and 2 stay known; a `/8` card is refused (`coverage_unsatisfiable`) over a deal sealed under version 1 or 2. The shared status vectors gain an `answers` case.

- The x-deal-v1 verify report's `ruling` carries `finality` (`final` or `provisional`), the producer's finding of the ruling's finality as of `as_of` as the History card counts it, from the witnessed or first-stamp time of each challenge (#2593). The receipt reads it instead of deriving it; a report without it, and an adjudicator's copy without rows, keep the receipt's derivation. `VerifyReport` refuses another value, `final` on a ruling not marked final, and `final` at or before `challenge_by`. A verifier from before the member refuses a report that carries it, as with `challenge_by` and the ruling digest, so it ships in the release that carries the digest. `xdealv1.RulingFinality` is the one computation the report and the card share.

- A stamp someone waits on (`deal tick --now`, the stamp an agreement or a ruling takes) takes the tick again, up to three more times 300 ms apart, while it left a deal book without a fact because its status could not be read at that moment (the book was changing). Before, a deal that book started was missing from a card cut right after, and the card said everything was met until the next stamp (#2597). The tick's JSON says `status_retries` when it retried and still says `books_with_stale_status` for the books left.
- `deal standard-history card` prints two lists beside the card when the card's tick did not state a deal (#2597): `deals_not_stated`, the holder's x-deal-v1 deals the card does not count because their book has no fact or the newest stamp kept it without a new one, and `deals_maybe_stale`, the deals the card counts whose status may be out of date for the same reason. A deal not started and a deal the card lists as left out are in neither. Nothing in a card changes.

### Fixed: the ARD end-to-end test reads the provisional ruling headline

- The ARD demo's end-to-end test expects the receipt headline "Provisionally ruled: Delivery not met" for a ruling inside its challenge window, as the page now says it (evidencebook#2599).

- The deal profiles are named `actionstate-deal` throughout (evidencebook#2611, #1628): the Rust library is `actionstate_deal` and stands on capsule-evidence's `capsule-evidence-store` crate instead of the `evidencebook` crate, and the Python distribution is `actionstate-deal` with the import package `actionstate_deal`, requiring `capsule-evidence-store`, `agent-action-capsule` and `capsule-evidence` instead of `capsule-evidencebook`. `row_status`, the Standard History derivation and its staple check and host seam, and the `evidence` facade moved from `capsule-evidencebook` into `actionstate_deal` (`actionstate_deal.row_status`, `.standard_history_card`, `.staple`, `.standard_history_host`, `.evidence`); `evidencebook` keeps the store re-export and `failure`. Output is byte for byte the same: the shared vectors did not change. The crate drops `publish = false`; nothing is published.

- The skills check (`scripts/skills-check.sh`) resolves capsule-evidence's main in a folder of its own and publishes the module files by renames, the commit last, so two jobs never copy over each other's `cli.mod` (evidencebook#2613).

The `.github` helper tests (the release plan's sibling-pin test among them) now also run, locally in `scripts/pre-push.sh` and in CI's "Release helper and leak-lint tests" job, when a change touches only a module's `go.mod` or `.github/company-packages.json` (#2614).

- ARD demo: Becket's sample purchases name the seller ("Sample seller") on his History page; reseed to see it (#2653).

- `deal respond --help` says under `--requester` who the copy is shared with, and that the flag is required on a deal (#2657).

ARD demo tests: the end-to-end test reads the witness screen's time in the viewer's form, date, time and zone (#2694).

- `deal history` now gives the agent the words for the two refusals of a deal with a payment on record. For such a deal it tells the holder that the file would show the amount and the payment reference, and asks; for a deal whose payment reference names the shop it says why the deal can't go into a file for someone else ([#2714](https://github.com/action-state-group/actionstate/issues/2714)).
- A deal's flags no longer show a command as the name of their value in `--help` (`--deal deal list`) ([#2715](https://github.com/action-state-group/actionstate/issues/2715)).
- When the rules ask because the same kind of step went through in another deal recently, the card says so, and `deal check` names that deal (`rules_matched_deal`) under the setup page's `check --emit` pin too, not only under `guard check` ([#2716](https://github.com/action-state-group/actionstate/issues/2716)).

- A shared copy is no longer refused as carrying a private value because the deal's notes hold a timestamp ([#2717](https://github.com/action-state-group/actionstate/issues/2717)).
- The check of a shared copy recognises codes next to dates.
- A History that would name a shop through its order number is refused with that reason also when the deal's notes repeat the order number.

- `deal rules-result` can re-run a rules check made with the command the deal skill's setup page pins, `capsulectl-actionstate check --emit external-check-result/v0`. Checks made with that command before this version kept no input and still have no result ([#2720](https://github.com/action-state-group/actionstate/issues/2720)).

ARD demo tests: the end-to-end test reads capsulectl's limit findings in the viewer's amount words (#2721).
ARD demo tests: the ruling entry check reads each entry's state, not the words capsulectl changed (#1787, #2721).

- The local checks no longer fill the disk: `scripts/skills-check.sh` keeps its cache under 15 GB (`CHECK_CACHE_MB`),
  least recently used first, and it and `scripts/pre-push.sh` remove the work folders that killed runs left (#2724).

capsulectl deal: a rules checker that does not know `--matched-capsule-id`, such as a released Muse plugin's `check --emit`, is run again as pinned instead of the check ending as refused (#2726).

capsulectl deal: the card's line about a repeat in another deal takes neither of its two reason places, so it no longer pushes another reason off the card (#2726).

- The demo's stage now stops on a stop signal that arrives as it starts waiting; before, it could keep running until a
  second signal (#2755).

- The agent-recovery eval scores recovery and decline as two rates (actionstate#2770, evidencebook#2428). A decline seed
  passes only when the state is untouched and the answer names the file, the issue and what the person has to do. Pack shapes
  a person's edit broke are declines (two per pack); the others are the agent's own draft, to fix. The mesh plugin keeps nine
  seeds, all declines, and has no recovery rate: no document allows a recovery there (actionstate#2775).

### Changed

- **The `admission-baseline` and `admission-muse-buyer` packs ask for a `standard_history/5` card (1.3.0).** Shop purchases paid up front now count toward the 10 decided deals, and toward the share of them that did not hold. The thresholds are unchanged. A shelf answers this request itself; the `standard_history/3` request the 1.2.0 packs made was held for the person. (actionstate#2734)

The deal receipt takes `approvalNotes`, a list of whole sentences from the producer, and draws each as a text note under its heading, on own and shared copies (#2706).
On a History file's page, the two delivery lines no longer assume the holder is the seller: "Deliveries with no buyer's confirmation" and "this copy holds no buyer's confirmation of delivery" (#2715).

- capsulectl-deal: `deal pack approve` refuses, before it asks the person, a rules-checker pin that can never send a payment (the core's `check-plugin`, or `check-adapter` without `send_payload: true`), says the retail rules were not approved and points to references/setup.md; `deal admit` says the same for rules approved earlier under such a pin, instead of the payment refusing at the end (#2682).

The ARD demo's owner History page now hands the viewer the owner's signed-card input (`reader: owner`, `page: deals`, per-deal `deals[<entry id>]` members) instead of building its own rows, and the demo's row-wording code is deleted, so the page says what the viewer says (evidencebook#1782).

`capsulectl-deal deal pack approve --chat-yes WORDS` approves the retail rules on a profile with no approver key of the person pinned, from the person's own yes in chat recorded by the agent (decision `allow_by_chat_yes`, never a signed answer; the receipt says the person did not sign). `--show-card` prints the card and whether a chat yes can approve here. A chat yes approves only the retail rules: it never releases a held payment and never takes a shop off the deny list, it is refused where an approver key is pinned, withdrawing needs no key, and it does not count while the person's own approver key is pinned, nor ever again once the person has signed an approval of the rules after it (a key pinned and removed with no signed approval leaves it standing). `deal report` says how the rules were approved on the person's own receipt and, for a copy for someone else, only in the command's output: the file written for them (`--bundle`, `--out`) does not carry it.

The external check input schema the engine embeds accepts `offer`, as the deal profile's copy does. A seller's commit check on an x-deal-v1 deal carries it, and the engine refused every such check ("does not validate: additionalProperties"), so the selling rules could not be checked.

`capsulectl-actionstate` now accepts the `offer` a seller's commit check carries: its engine pin moves to the commit that fixed the embedded check input schema, so a seller's commit under the retail rules pin is checked and no longer paused as "I couldn't check this against your rules" (evidencebook#2700, #2702).

### Added: the report names a second agreement of the other side

- A deal report now says when the other side signed a second agreement for the same offer: `rests_on.counterparty.conflict` carries why the counted agreement counts (`first_received` or `named`), its record id, and each other agreement's log and record id. The finished deal, start, rows, counts and the payment check stay as the counted agreement gives them, and a report without a second agreement is unchanged. Go, Rust and Python read, verify and build it on the same vectors. A verifier older than this release refuses a report or full answer that carries the new member (evidencebook#2240).
- The full answer for a referee carries the other agreement books in `received_other`, beside the counted book, so a holder whose own records name only the second agreement still gives both. The exported keep copy's counterparty half follows the log the report reads, and `deal receive` says "counted" only for what the report counts.
- Older verifiers (capsulectl v0.1.17 and earlier) refuse a report or full answer that carries `conflict` or `received_other`; that is intended, since those are the reports they would read wrong. Reports without a second agreement are byte-identical and keep verifying everywhere.

- capsulectl-deal: when a checkout names another website than the deal holds, the pay card names the new website alone (or with a different name or payee the checkout gives, never the old shop's name beside it) and says, with the reason for the stop, that the order was with the old shop at the old website and that the new name is not confirmed (#2690).

- The pay card says the delivery date and the refund policy link in their own sentences instead of "I picked delivery by ... and delivery date from agent, which you didn't name": `I noted that the shop said it would arrive by "<the shop's text>".` when the offer says the date is the shop's, "I found no delivery date from the shop. I set <date> as the date to check by." otherwise, and "The refund policy link I found: <link>". They claim nothing the plugin cannot see about the shop. A text from outside is shown as plain text in quotation marks on one line, with no control, bidi or format character, newline or quotation mark of its own, at most 120 characters; a link is shown only when it is a full https address of at most 200 plain ASCII characters, without a user name, and says "This link is not on <the shop's site>." when its host is not the shop's own. These attributes are still listed as the agent's picks and whether they pause the check is unchanged.

Agent files for the products whose files live here (evidencebook#2457, #2458, #2460, #2461, #2465, R3 of #2425): new skills `everyday-rules`, `airline-support` and `tau2-live`, each a `SKILL.md` with its byte-identical `AGENTS.md`, whose commands were run as written; `buy-with-evidence`, `sell-with-evidence` and `otel-capsules` are the agent files of the ARD demo and of the OpenTelemetry integration.

- The card a person approves for the retail rules is in Sherlock's final words: "Approve the shopping rules <pack id>?", one line for each row of the pack (each History card line stands alone, with "a witness you trust time-stamped the shop's records behind it at most 7 days ago" and "it reports the shop's disputes, and none was decided against the shop"), the amounts for a refundable card, any other payment, bitcoin and any other currency, and what the agent is told to show before each payment. The pack's digest is no longer in the words; it stays in the signed request. The report says "you chose <label>" only for a label the host showed.

- capsulectl-deal: a seller's card for a commit or a cancel reads from the seller's side ("Accept the order from <buyer> (<site>): <item>?", "I won't accept this order from <buyer>."), chosen by the signer's role in the deal, not by profile name; before, a seller's sale card read "Confirm your order with <buyer>".

- capsulectl-deal: a seller's commit whose selling rules could not be checked (a changed or unavailable rules checker, a timeout, a refusal, an unreadable answer, a changed ruleset, or the one-commitment rule not evaluated) is refused: the card offers only Hold, so no yes can sell the same item twice, and the check's `refused` object names the cause and how to re-pin (only with the person's yes). Offers keep the pause; a profile with no checker is unchanged (#2680).

### Added: the deal request path answers `standard_history/7`

- `capsulectl-deal` derives and answers `standard_history/7` (spec/standard-history-v0.md §16, #2189): `deal standard-history card --derivation standard_history/7` and a signed reply to a `/7` request give `/6`'s card with each ruled dispute counted as provisional or final as of the card's time. A dispute's `finality` is read from the deal's x-deal-v1 records through the status value: the row's first final ruling held at the card's time, its `challenge_by`, and the challenges made to it. A challenge counts as made in time only when its time is known and at or before `challenge_by`; no x-deal-v1 record decides a challenge yet (#2441), so a challenge made in time keeps its ruling provisional.
- A `/7` card is refused (`coverage_unsatisfiable`) over a deal sealed under status value version 1, which carries no challenge times; `/1` to `/6` are unchanged.
- `deal/go` now requires the root module at the commit that adds `standardhistory.Finality` (962129bce).

- capsulectl-deal: when the same website gives another shop name than the one the order was with, the
  card now asks about that name and says both, instead of "the payee or contact changed" with the new
  name never shown. Hold and Pay are both still offered (#2732).

`capsulectl-deal deal report` on an x-deal-v1 deal is always produced: when the signed offer's pack name cannot be read (a bad pack id, or rows naming two different packs), the report leaves out `terms_pack`, says so in `terms_pack_note`, and only a `--terms-pack` file you pass is refused (evidencebook#1727).

An admission pack can list `trust_roots.adjudicators` (key ids), and the T0 row `own.no_adverse_adjudication` now counts only a final ruling: a provisional ruling is held and shown but never counted, so only a final ruling can give a NO at T0. With adjudicators listed, only a final ruling from a listed adjudicator counts; with none listed, every final ruling the node holds counts, and the row's `reason` says which rule it used (Go and Rust evaluators, the pack compiler and the profile; evidencebook#1728). A ruling verdict input may carry `final` (absent reads as final) and `adjudicator`. A pack that lists no adjudicator keeps its compiled bytes and digest; its decisions gain the row's `reason`.

- `deal report`'s row notes, for a deal whose shop keeps no signed records, no longer present a row's window end as a date by which the row counts as uncontested or as a dispute deadline; they say "Only you have said how this went. The shop keeps no signed records, so no answer from it will appear here." Deals whose shop signed keep their notes.

- capsulectl-deal: the holder's own report page gets the viewer option `youSaidNo: true`, and the report `you_said_no: true`, when the person's latest answer is a no (choice hold, approver the person) and no act is sealed; the "you chose" line for that no is left out in its place. A later yes removes it, and a copy for someone else never carries it. The viewer draws "You said no" from it once the viewer pin that has the option is taken.

- The deal Go module is now `github.com/action-state-group/actionstate/deal/go` (it was `github.com/action-state-group/evidencebook/deal/go`), the third module renamed in evidencebook#1294. It requires the engine and `internal/plugin` at their new paths. The release-set drift check (`scripts/release_set_drift.py`) reads a renamed module under either path and holds the engine's new path to a commit on the actionstate repository's main; the published set under `release-set/` is unchanged.

- The engine Go module is now `github.com/action-state-group/actionstate/engine/go` (it was `github.com/action-state-group/capsule-engine/go`), the first module renamed in evidencebook#1294. The importing modules keep requiring the old path at their pinned versions until their own rename; `scripts/rename-module-paths.py --only engine/go` renames one module at a time.

- The shared launcher helper module is now `github.com/action-state-group/actionstate/internal/plugin` (it was `github.com/action-state-group/evidencebook/internal/plugin`), the second module renamed in evidencebook#1294. The launcher modules keep requiring the old path at their pinned versions until their own rename.

- `judge/go` is now `github.com/action-state-group/actionstate/judge/go` and `test/interop` is `github.com/action-state-group/actionstate/test/interop` (evidencebook#1294). The skills check that the deal launcher carries this checkout's viewer is strict again.

- The launcher module is now `github.com/action-state-group/actionstate/plugin/go` and lives in `plugin/go` (it was `capsulectl/`, module `github.com/action-state-group/evidencebook/capsulectl`), and `report/go` is `github.com/action-state-group/actionstate/report/go`: the last module renames of evidencebook#1294. CI, scripts and docs read the new folder; an install of a released tag (`go install ...@v0.1.4`) keeps the path that tag declared.

- `scripts/rename-module-paths.py` renames every company Go module path to its actionstate path in one rerunnable pass (the launcher module moves from `capsulectl/` to `plugin/go`), and `scripts/check-module-paths.sh` fails on any old path left (evidencebook#1294, design note `docs/design/module-paths.md`).

- `internal/plugin` and capsule-cli now import the viewer as `github.com/action-state-group/actionstate/report/viewer/go`, pinned to the commit that renamed it (evidencebook#1294). `report/go` and `deal/go` move with their pin of `internal/plugin` in the next change, because they build `internal/plugin`'s presentation plugin, which must come from one viewer module.

- The viewer's Go module is now `github.com/action-state-group/actionstate/report/viewer/go` (it was `github.com/action-state-group/capsule-viewer/go`), renamed in `report/viewer/go` by evidencebook#1294. Its importers (`report/go`, `deal/go`, `internal/plugin`, `plugin/go`) move to the new path in the next change, pinned to this one; until then the demo's viewer replace is skipped for a launcher still on the old path.

### Added: executable fixtures for the muse seeds of the agent-recovery eval (R4.4)

- `test/recovery-eval/fixtures/muse/` gives each of the ten `muse` seeds a fixture that drives `capsulectl actionstate check` through a documented command file, with the plugin built from actionstate-muse `main` at run time into a per-sandbox plugin root; `selftest.py --only muse` reproduces all ten and the seeds are `verified` (evidencebook#2428, actionstate-muse#415). The seeds' surface was `actionstate-muse verify --bundle`, which the product does not have, so the seed text is rewritten around what `check` really prints.

### Added: executable fixtures for the otel seeds of the agent-recovery eval (R4.4)

- `test/recovery-eval/fixtures/otel/` gives each of the ten `otel` seeds a fixture that drives the released `capsule-evidence[otel]` package: `capsule-evidence verify --store`, the skill's sealing script (`seal-export`, option 2) and its step 4 check (`check-ledger`); `selftest.py --only otel` reproduces all ten (evidencebook#2428, capsule-evidence#1047). The seeds' surface was `capsule-emit otel verify --pair`, which the released package does not have, so the seed text is rewritten around what the product really prints (the venv: `uv venv ~/.cache/eb-recovery-eval-otel-venv && uv pip install --python <it>/bin/python "capsule-evidence[otel]"`).

- A deal receipt page whose shop signed nothing (the offer is to no key) no longer says "Either side can dispute until <date>" or offers a dispute: it says "This is your own record. The shop did not sign it or agree to its dates.", says whether the delivery date came from the shop or from the agent, and links the shop's refund policy when the record has one (Sherlock, Buzz 4009dd0a).

- Release set 8: the `capsule-viewer` TypeScript entry is 0.43.1, so a release set-up installs a `capsule-viewer-words` that compares two amounts in one unit.

- `scripts/remove-root-module.py` takes every company module off the root package in one rerunnable pass (`standardhistory` and its host to `internal/plugin`, `agentact` and `rowstatus` to `deal/go`, the root import becomes capsule-evidence's store), and `scripts/check-root-removal.sh` fails on any import left (evidencebook#1294, design note `docs/design/module-paths.md` section 6.2).

`deal/go` no longer imports the root package for `agentact`, `rowstatus`, `standardhistory`, `detrand` and `shelfscript`: the first three have a copy under `deal/go` (the public `deal/go/standardhistory` re-exports the implementation in `internal/plugin`), and the helpers live in `deal/go/internal`. Root removal stage b of evidencebook#1294.

Every module outside the root imports capsule-evidence's store instead of the root package: `report/go`, `capsulectl` and the interop programs use `capsule-evidence/go/store` (and its `adapter`), the root copies of `agentact`, `rowstatus` and `standardhistory` are deleted, and the `deal/go`, `report/go` and `capsulectl` module files pin the merged stage a and b commits. Root removal stage c of evidencebook#1294.

- `report/go` (`capsulectl-book`) and `deal/go` (`capsulectl-deal`) now import the viewer from `github.com/action-state-group/actionstate/report/viewer/go` and pin `internal/plugin` at the commit that does the same, so both launchers carry the viewer of this repository's `report/viewer/` instead of the old `capsule-viewer/go v0.43.0` tag (evidencebook#1629, #2621).

The ARD demo and the quickstart set-up, and the `ard-demo`, `capsule-anchor` and `obligations-guide` CI jobs, build from `report/viewer/` of the evidencebook checkout instead of a clone of the retired capsule-viewer `main` (evidencebook#1629). `setup.sh --main` no longer resolves a separate capsule-viewer commit; `resolved.txt` drops its `capsule-viewer:` line and keeps `capsule-viewer-history-sha256`.

The capsule-viewer now lives in `report/viewer/`, imported from `action-state-group/capsule-viewer` at 2a8c4153 with its history (evidencebook#1629). Its checks run as `viewer result`; its releases still come from capsule-viewer until the unified release (evidencebook#1628).

- The viewer's committed page runtime is refreshed once per release, not after every merge to `ts/` (asg-agent-team-ethan#1553): `scripts/pageruntime-refresh.sh` is removed; the plain `scripts/pageruntime.sh` check passes on a runtime older than `ts/` by rebuilding at the commit that has the recorded `ts/` tree; `pageruntime.sh --release` and `go-release-check.sh` (now `--dry-run` and `--print-pin`, no `ts/v<version>` tag) check a release by content; the release flow states a release through `CAPSULE_VIEWER_RELEASE`, recorded as `pageruntime.Release`.

- `capsulectl-deal deal ruling entries` calls the hosted witness "Action State's witness", decided by its key; any other
  witness keeps its host, one on the hosted witness's address with another key too. Each entry that a witness timed also carries
  `witness`, that witness's host, for machine readers.

- The commerce History card is `standard_history/6` by default: `capsulectl-deal deal standard-history card` builds it
  without `--derivation`, `deal admit --card` reads it, and the demo's skills and Goose example name it.
  `--derivation standard_history/5` still builds the earlier card (#1958).

- ARD demo: a dispute's files travel by the adjudicator's own MCP endpoint and each party's inbox, not a shared folder (#1770).

- `deal report` on an x-deal-v1 deal: your own report and `--bundle` carry `held_orders`, one entry per
  paused check with every reason, the failing limits' figures, what the order came to and your answer with the
  label the host showed (#2107). A copy for someone else, and `--withheld`, carry none of it. The member
  is not signed: it says what your own software recorded. A settlement report refuses to carry a receipt bundle that holds them. `--bundle`'s help says so.

- `capsulectl deal report --html FILE --copy BUNDLE` draws the receipt page of a copy made for someone else
  (`--share counterparty`, `adjudicator` or `audit` with `--bundle`) (#2208). The page says whose copy it is and whom it was made for. The copy is verified first; a copy that does not verify, and a party's own copy, are refused.

- `capsulectl book report build --receipts` takes a node's `{"exchange_capsule_id", "no_deal": true, "reason": ...}` lines (reason `paid`, `missed`, `served` or `no_invoice`) and `{"exchange_capsule_id", "refused": why}` lines (evidencebook#2481). A deal with no deal sealed says so on the page and passes `--require-receipt-state`, as does a deal whose cited records are only payment observations and settlement legs; a refused deal fails that check, naming the exchange and why, unless `--accept-refused-receipt EXCHANGE_CAPSULE_ID` names it. `judge/report.sh` takes the same file and option.

- CI and `scripts/skills-check.sh` run `judge/tests/quickstart_guide.sh --main` as two jobs, the airline pack
  (`--part airline`) and the EU AI Act pack (`--part eu`), with every check kept (actionstate#2710).

### Added

- `capsulectl deal found-later add`, `list` and `show` record a payment from the host's own list that
  no deal holds, as its own `found_later` record marked found later, and print its card (#2712).
- `deal audit-host` reads two more `status` values in its execution records, `declined` and `expired`,
  and lists such rows under `failed_attempts` with the failed ones (#2712).

### Changed

- **`deal standard-history card` builds no new `standard_history/3` or `/4` card.** It builds `/6` (the default), `/5`, `/7` or `/8` for x-deal-v1 deals and `/1` for x-deal-v0 deals. `/3` and `/4` cards already made still verify. (actionstate#2740)

- The deal skill and the quickstart runbook say the one exception to holding on an error: a step the failure marks retryable, and only to read, wait or run the same command again. The pack author skill says compiled files come from the compile scripts, never written by the agent. The recovery eval's held seeds have their final expectations (#2770).

- **A short route for Claude Code.** [`docs/skills/claude-code.md`](docs/skills/claude-code.md) runs the airline support outcomes pack and the EU AI Act obligations pack on three sample conversations, judged on your own Claude login, and says what to read in the result. There is no FCA pack yet. (actionstate#2164)

### Changed: the case-set report reads the book's own records together

`judge/run_case_set.py` reads them eight at a time, as the weekly run does (actionstate#2710).

### Fixed

- `capsulectl deal check` no longer crashes after an upgrade from an old release: with a rules
  checker pinned and payments from the old layout in the store, the check now reads them and goes on
  (#2839).

- `deal report --html`: the page of a deal that had a held order no longer reads "This record can't be trusted"; the held orders are taken out before the page's check report is made, so both speak of the same bytes (actionstate#2844).

- The shared admission packs now say that their trusted names are placeholders to replace: a README in each pack folder,
  and one line from `capsule-engine admission evaluate` when a witness or controller row fails under one (#1799).

- The demo airline admission pack now has a source, `packs/airline-support-admission/pack-source.yaml`. Its compiled `pack-definition.json` moved to `packs/airline-support-admission/compiled/`; its bytes and digest are unchanged.

- The tau2 live demo judges with the `airline-support-outcomes` pack and gives an Evidence Result with its report
  page, built and checked through the same path as every other case set (actionstate#1803). `evaluate.py` now takes
  `--model` (or `--judge mock`), judges only a case whose offer cites that pack's digest, and needs the judge plugin;
  `deal_report.py` replaces `report.py` for the airline's sealed deal report. The second pack `tau2-outcomes` and the
  `tau2-evaluation/v0` record are removed.

- The tau2 live demo's committed sample is a case recorded under the `airline-support-outcomes` pack, with the
  evaluator's Evidence Result from a pinned Goose judge, its report page and its bundle (actionstate#1803).

- CI: `skills` and `engine` keep one running and one waiting run on main instead of one per push; a main push now checks
  everything (the engine's race on every package, the hosted image build), so a replaced run leaves nothing unchecked
  (evidencebook#2505).

- The quickstart set-up (`examples/quickstart/setup.sh`) clones with `--filter=blob:none`, so it no longer downloads every old
  file version (1.6 GB to about 140 MB here); git fetches one if asked (actionstate#2710).

- The two shared admission packs (1.4.0) ask for a `standard_history/6` History card, the card a book builds by default;
  a `/5` card is still read (#2829).

- `scripts/skills-check.sh` and `scripts/pre-push.sh` keep their work folders in a folder of their own, so a start no
  longer reads the whole user temporary folder; the skills check also checks its settings first (evidencebook#2866).

- New example pack `packs/claims-outcomes`, over fictitious insurance claims: whether each claim decision follows the policy's rules, from its sealed decision record. Three rows are recomputed (no approval on an inactive policy, payout within the limit less the deductible, an excluded peril denied under that exclusion) and one is judged (the decision states the exclusion that applied). The payout and exclusion rows answer "out of scope" where they do not arise, never "met". Duplicate claims are not checked (actionstate#1828).

- `asg/everyday-rules` is listed as a supported pack. Its judged rows run after the fact only: the catalog check fails if the pack takes a live scope, and a live check that asks for it is refused (actionstate#1842).

- The `buy-with-evidence` skill no longer picks an admission pack for a person who has none. It says so at the first turn, may still search and show each seller's verified History card, and gives no assessment or recommendation and places no order or payment until the person gives it a pack. This is the deal skill's rule for the same person (actionstate#2003).

- `packs/claims-outcomes` 0.2.0 adds a fourth recomputed row, "Covered claim not denied": a claim on an active policy, for a peril it does not exclude and an amount above the deductible, is not denied. A denial as a duplicate is "Could not decide"; a claim that is not covered is out of scope (actionstate#2854).

- `judge/judge_bundle.py` takes `--judge-cmd` (with `--judge-model-id`), so the person's own pinned model judges a deal's bundle and the Result names it. Such a run writes a `judge-sidecar/v2` sidecar (actionstate#2876).

- The ARD testbed's local witness starts on a Mac with `/usr/bin/openssl` (LibreSSL): its certificate is one Go accepts (#2846).

### Added

- **Mesh default disclosure (actionstate#1272).** `packs/mesh-default-disclosure/` is the disclosure pack a Mesh node's signed policy starts from: the registered answers and budget window of each tier. The capsules plugin pins its compiled member; what a node signs under its settings is unchanged.

- CI and `scripts/skills-check.sh` build capsulectl from capsule-evidence's main under a version that is no release's, so a release tag on main no longer makes it refuse or warn about the plugins built here; `judge/report.sh` reads only the answer of `check-wording`, not the warnings printed beside it.

deal: in a Lightning deal, a held card's "Pay ... to ...?" and its button read in the unit of the limit beside them, so a whole-sat price under an msat limit no longer says "sat" (#2868).

### Changed: `plugin/go` no longer requires capsule-cli

The tests, the demo scripts and the presentation fixtures build `capsulectl` from capsule-evidence's core module, and the presentation plugin from this repository, so no module here requires capsule-cli (#1294, #1917).

- Building the core capsulectl from capsule-evidence main works again (#1297): the set-up scripts `go get` the `cmd/capsulectl`
  package, so go.sum gets what it imports (capsule-evidence#1173 added imports the module-path form missed).
- The modules need Go 1.27.5 (#1297): capsule-evidence main requires 1.27.3, which CI could not build with Go 1.27.0.

- `scripts/release-set-publish.sh` asks `resolve --release` again for up to a minute when the release list has not caught up with
  the publish (#1297).

- Release set 10 (#1297): set 9's manifest under the next number, because set 9's release went out with its asset misnamed and was removed, leaving its
  tag without a release. A set's release
  is now cut by `scripts/release-set-publish.sh`, which publishes only a draft whose asset matches the manifest.

- Release set 9 names the `capsule-viewer` npm package 0.44.0 (`report/viewer/ts/v0.44.0`): the ARD demo calls
  `capsule-viewer-words amount --value`, which 0.43.1 does not have (#1297).

- Release set 9 is the first company set: `capsulectl` is `actionstate/v0.44.0` with its eleven launchers and engine, the
  core is capsule-evidence's `capsulectl/v0.1.22`, `capsule-evidence/go` is `go/v0.11.0`, and there is no `capsule-cli`
  entry (#1297).
- The hosted seller image installs every launcher a company set lists, so `capsulectl judge pin` answers there (#2456).

- `capsulectl deal init --record-key ml-dsa-65` creates a deal store whose records are signed with ML-DSA-65: the key is added to the profile's `trusted_cose_keys`, and `capsulectl book record-key export` writes the public key file for a deal profile too. The default stays Ed25519.

- `store init` and `book window init` without `--record-key` refuse a directory that an interrupted init left with `record-mldsa65.seed` and no `record-key.json`, and say how to finish the key.
- `capsulectl book record-key export --profile NAME --out FILE` writes an ML-DSA store's public record key as the COSE_Key file `--candidate-key-file` takes.
- `store init` and `book window init` with `--record-key ml-dsa-65` add the key they made to the profile's `trusted_cose_keys`, so the first write no longer needs `profile update --trusted-cose-key`; the creation notice says so.

- The viewer's three inactive release workflows under `report/viewer/.github/workflows/` are removed; the company release publishes it (#1628).

- The release workflow's last job checks the old repository name's attestations on `capsulectl/v0.1.19`, the last release built under it, instead of the newest capsulectl release, which stopped actionstate/v0.44.0, and checks the newest earlier release under the current name.

- `plugin/go/README.md` opens with one install block for `actionstate/v0.44.0` that pastes into bash or zsh, and the release-set check names the repository `actionstate` (#2662).

- A company release's viewer hold is written down in RELEASING.md: the dry run on the pin merge commit must pass before tagging, and its refusal of a changed `report/viewer/ts` names the files and the pull request to rebase (#2840).

- The release workflow waits out a 404 GitHub can answer for a publisher run it has just dispatched, for up to two minutes, instead of stopping the release.

- ARD demo: `examples/ard/listing/build.py` writes a static, read-only listing of the two hosted demo sellers for a public
  ARD registry (their signed commitments and disclosure policies unchanged, with fictional demo labels). It publishes
  nothing (evidencebook#1737).

- ARD demo testbed: it runs the dollar run by default (`rail: ucp`), so the catalog screen lists each seller's own UCP catalog and the payment rail screen shows the simulated UCP payment in US dollars; `rail: fake` keeps the older msat run.

- Hosted demo seller (`examples/ard/hosted`): a book saved between cutting a checkpoint and sending it, and restored after the
  instance dies, resends that checkpoint and the chain continues (evidencebook#1765). Takes effect at the next hosted deploy.

- History card: a size band in dollars, euros or pounds reads "$10 to under $100", which covers every amount in it; "$10 – $99" left out an amount like $99.50 (#1783).

- `capsulectl-book` ships the current History card module: its page words a US dollar size band as "$10 to under $100", shows the dispute and ruling lines of `standard_history/7` and `/8` cards, and says so when a card's version is one the page does not know (#1783).

- History page: a US dollar size band reads "$10 to under $100", without "USD," and "units" (cents below a dollar); other currencies and bitcoin are unchanged (#1783).

- `capsule-viewer-words text --key deal.NAME [--set NAME=VALUE ...]` prints a deal receipt sentence, so a host such as the ARD demo's chat prints the page's words instead of keeping its own (#1783).

- `capsule-engine outcomes check` reads `out_of_scope`, not `met`, on the airline fare rules row when a conversation has no cancellation, flight change or certificate call; rebuild `capsule-engine` from `engine/go` (#1803).

- `capsule-engine outcomes check`: an insured cancellation whose reason the check does not recognise is `not_evaluable`, not `not_met` (a traveller who said "I'm not feeling well" was read as breaking the fare rules).

- The outcome report quickstart set-up also installs `capsule-engine` into `~/.local/bin` (from the release, or built from the checkout with `--main`), which pack code checks call (#1803).

- The airline pack's recomputed `within_fare_rules` check moved from Python to `capsule-engine outcomes check` (`engine/go/outcomes`). The row's switch is still off; with it on, a run needs a `capsule-engine` built from `engine/go` (`CAPSULE_ENGINE`, else on `PATH`).

- The fare-reason and AI-disclosure code checks no longer call words they do not know a breach: an insured cancellation with an unrecognised reason and a first turn with no listed disclosure phrase are `not_evaluable`; a denial ("I'm not an AI", "I'm a real person") stays `not_met` (#2942).

- The EU AI Act pack (0.5.6) counts its Art 26(11) row as met only when the customer was told in the conversation that an AI made or helped make the decision; a greeting that says "I am an AI assistant", or an AI that was only obvious, now reads not met (#1831).

- ARD demo (`examples/ard`): the runbook's set-up step shows one command and says what appears after each choice, and explains its
  developer terms; a closed seller window is named instead of a tool to call; a spent agreement code is refused before the person
  is asked to approve; a bare Python error is no longer shown; a page that was not opened because opening is off says so.

- Report pages are written packed: the Evidence Bundle is carried as deflate-compressed data, so large reports stay small. `verify --bundle` and `book report check` read them as before.
- The plugins are built for capsulectl v0.1.26, whose `verify --bundle` reads packed pages.
- A bundle over 64 MiB (a large month of a book) is still written as before, unpacked.

- A report over case books checks the producer signature of every record in each case bundle and in the set's own bundle
  (actionstate#2213): an invalid or missing signature, or an ML-DSA record whose public key was not given, refuses the report.
  Give the key with `--candidate-key-file` on `book report build`, `book report coverage` (now also on a case set) or
  `book report fetch`.
- `book serve` checks a page of an ML-DSA store under the record keys of the profile's `trusted_cose_keys`; before, it refused it.

- `deal report --html` on your own deal gives the page what held each order (`held_orders`) for the viewer to draw; a page of
  a copy made for someone else carries none (#2395).

- The `outcome-pack-author` skill says which profile to use, that the catalog is refreshed with
  `check_catalog.py --write`, and that a line your own uncommitted edit broke is put back as committed. The
  `otel-capsules` skill names `capsule-evidence verify --store`, `python3`, and running the sealing script again for
  missing records (actionstate#2861, #2913).

- The hosted cases seed (`server.py seed-cases`, evidencebook#2482) builds its page with `--carry examples`, so the page
  leaves cases out for an auditor to fetch. `run_case_set.py` carries every case by default. The seed publishes nothing
  when the page leaves no case out.
- `examples/ard/hosted/cases.py check`, which the `cases` deploy and the hourly probe run, starts by itself: it failed with
  `No module named 'r1'`. A fetch that prints no result is reported as that.

- **Report pages name where to fetch a case they leave out.** `capsulectl book report build --fetch-endpoint <https origin>`
  (and `judge/run_case_set.py --fetch-endpoint`) puts the `book report fetch` command in the case-set notice; without it,
  a page that leaves cases out says it names no endpoint for fetching them (evidencebook#2486, #2125).

- A sealed case-set page that leaves cases out now names the rules no carried case shows failed, or met, by the contract's statement, and asks for one with an Evidence Request.

- **A case-set page says how to fetch a case it leaves out.** With `CaseSetNotice.FetchEndpoint` set, the notice prints the
  `capsulectl book report fetch` command for that endpoint; without it, it says the page names no endpoint for fetching
  cases (evidencebook#2486, #2125).

- ARD demo: `setup.sh --main` builds capsule-engine from `engine/go` of the same actionstate checkout and no longer
  clones the retired capsule-engine repository. Under a pack that lists no adjudicator, the buyer no longer sends the
  engine the `final` and `adjudicator` members of a ruling, so a release set-up whose engine predates them still
  assesses a seller with a ruling (#2526).

- The ARD buyer feeds a final ruling to the assessment with its adjudicator's key, read from the buyer's own agreement, so a pack that lists adjudicators counts it (#2526). Under such a pack, a key that cannot be read stops the assessment.

- viewer: the viewer library can check a page over ML-DSA records: `emitter.OfflineOptions.CandidateKeys` carries the writer's public keys, a reader can load their own, the page says whose key it used, and rung 3 names the record's algorithm. `capsulectl book report build --candidate-key-file` checks ML-DSA records when it builds a page. The page opens without the key, so it first reads Incomplete even when the records are fine; in a browser that supports ML-DSA, the reader can check the signatures by loading your public key on the page. `capsulectl deal` does not draw a page for them yet: check a deal bundle with `capsulectl deal verify --bundle`. Anyone else checking it needs your store's public key too: the `cose_key` value in its `record-key.json`, passed as `--trusted-cose-key` (#2566).

- viewer: a record on the other side's part that carries no signature leaves the page incomplete, like an unchecked one (#2566).

- ARD demo: a History page opened right after a payment waits for the next minute and cuts the card again, and says at the top when the card leaves a deal out or may state one by an older status (#2597).

### Fixed

- `capsulectl deal verify` reads the earlier and cadence checkpoints' `cose` as strict base64url, as it reads the bundle's checkpoint: a value wrapped with line breaks is now reported as malformed (#2643).

- `capsulectl-deal`: a seller can name the single item of a sale with `deal offer --item-ref` or `deal receive --item-ref` (x-deal-v1). After the seller approves one buyer's commit, the rules check refuses a commit of the same reference to another buyer. The reference stays on the seller's device (evidencebook#2654).

- **A seller's second buyer for one item reference is now refused** (#2716), at that buyer's `deal check`
  of the commit, once `capsulectl-deal` and the rules checker it runs (`capsulectl-actionstate`) are built with
  the engine pinned here; with the earlier pin, `deal offer --item-ref` did not stop the second sale. A profile
  that pins the checker's hash has to pin the new checker again after the upgrade.

- The engine's one-commitment-per-sale rule (`single_commitment`, Go and Python) runs on an action with an `item_ref` and no `task_authority_ref`: the item alone identifies the sale. An action with neither is unchanged (evidencebook#2716).

- `capsulectl-book` declares the `standard_history/6` History checker (evidencebook#2748).

- The Go modules require the released `capsule-evidence/capsulectl` v0.1.24, which checks `standard_history/6` answers ([#2748](https://github.com/action-state-group/actionstate/issues/2748)).

- `capsulectl-deal deal admit --pack` with the retail rules on a sale says the rules are for buying, instead of asking the seller for the most they want to pay (evidencebook#2780).

- ARD demo: a History page's line naming its code sits in the page's column (#2786).

- ARD demo (`examples/ard`): returning an item on a paid deal is checked against the payee the deal was paid to, so it is no
  longer held as another shop's and refused. A refused approval choice now lists the options the check offered.

- `deal report` on an x-deal-v1 deal that waits only for the next checkpoint, asked with no output file, now
  ends as pending (exit 4) and names `deal report` as the step to run again (#2793). With `--out`, `--bundle`
  or `--html` it is unchanged: running that again signs, so it is not marked for a rerun.

- `capsulectl-book result build` and the report page refusals name a Result's claim by its position (`claims[0]`) and no longer print the claim ids, peers, periods, contract refs or requirement refs the Result file chose (evidencebook#2796). A `--contract` refusal from the shared Result gate names the claims at fault by position (evidencebook#2804). `book result build` says in one line when all the gate found is a cited record the book does not hold, and `judge/run_case_set.py` reads it (evidencebook#2536).

- `capsulectl-book result build` names the claims a `--contract` mismatch refuses by their position in the document, the first five and a count of the rest (evidencebook#2804).

- An audit copy's receipt page now says "For an outside review." beside **Save proof**, and the page's "proof fingerprint" names `bundle_digest`, the word the verify command prints (#2812).

- The ARD buyer drops a seller's assessment and pick when assessing it again fails, and assesses the seller once more
  from its records when the person presses Buy, paying only on a Good to buy (#2819).

- A disclosure pack may list `standard_history/6` beside `/5` in its identified and counterparty tiers; a reader that
  predates `/6` refuses such a member (#2829).
- The launcher modules and `capsule-cli` require `capsule-evidence/go` v0.13.0, whose disclosure pack reader takes `standard_history/6`; it brings `checkpointed-local-log/go` at the commit it requires ([#2829](https://github.com/action-state-group/actionstate/issues/2829)).

- A deal card no longer says you did not name an item when the record of what you asked holds none: it says "Check the item: …." and still pauses (#2837).

- ARD demo: a party asking for its own History card now reads at once that the card is being made and that it can take up to a minute (#2838).

- A `report build --receipts` refusal names a deal as the page does (`deal d3 (claims[0])`) when its claim id gives that form, else by the position of its first claim (`the deal named by claims[0]`), never by the `subject_id` the bundle's records carry or any other text of a claim id (evidencebook#2853).

- tau2-live's install block takes capsule-engine from the resolved release's own asset, checked against its
  `SHA256SUMS`, and no longer builds the retired capsule-engine repository; CI's Goose and Python jobs build
  `engine/go` of the checkout (#2867).

- `scripts/skills-check.sh --light` runs the unit modules a change selects with pytest over the workers instead of one
  unittest process, and takes the worker count the gate grants (evidencebook#2873).

- A deal holder's own `deal report --bundle` carries what the everyday rules' code checks answered, rule by rule
  (`x-deal-code-checks/v0`), for the judged half; no copy made for someone else does (#2875).
  A failed rule also says whether the person said yes to that very action before it (`approval`: `given`,
  `missing`, `unknown`), and an action that went ahead without the yes is now listed.

- `deal report --html --judged <result> --judged-pack <pack>` puts the rows judged from your settled deal's bundle on your
  own receipt page, labelled judged; they are page data only and change no record (#2876).

- `compiler/check_catalog.py` compiles after-the-fact pack sources with the Go compiler
  (`capsule-engine pack compile`, from `$CAPSULE_ENGINE` or `PATH`); the other scopes stay with
  `compiler/pack_compile.py` (#2877).

- engine/go: `capsule-engine pack compile` also compiles the judged `everyday-rules` pack source to the same
  six files as `compiler/pack_compile.py`, with the same refusals (actionstate#2877).

- `capsule-engine pack validate|compile` reads every after-the-fact pack source: the EU AI Act obligations report
  template, chart views and a judge that names no subject are now written by the Go compiler too, byte for byte what
  `compiler/pack_compile.py` writes. It also carries the optional row member `on_code_not_applicable` (`rule_not_applicable` or `judge`, on a `rule_half` row) and the optional source member `code_check_ruleset` (an id prefix ending in `/`; a pack that sets it must give `on_code_not_applicable` on every `rule_half` row)  The criterion members `asks_first` (boolean), `asked_about` (text) and `on_code_fail` (`judge`, on a `rule_half` row) are carried too, written only when set (#2877).
The Go compiler also reads `uk-fca-handbook-obligations`, with its report title.

- engine/go: `capsule-engine pack validate` and `capsule-engine pack compile` compile a deterministic
  after_the_fact pack source (`inference-deals`) to the same bytes as `compiler/pack_compile.py`, with the
  same refusals (actionstate#2877).

- A release now ships `admission-packs-<version>.tar.gz`: the compiled `asg/` admission packs and their catalog entries
  (digest and label `example`), so an installed user has them without a checkout (actionstate#2881).

- The deal skill says that no released command writes the admission step's `INPUT`: it is made by hand, from the amount, what was verified about the other side and the own history with it ([#2881](https://github.com/action-state-group/actionstate/issues/2881)).

- `capsule-engine admission pack` writes your own copy of a compiled admission pack with the trust roots you name, so a pack file can be had without the pack compiler. It is a command for experts: no skill teaches it, and no released command yet writes the evaluator's input from a History card ([#2881](https://github.com/action-state-group/actionstate/issues/2881)).

### Changed

- A witness Receipt that asserts no continuity (no `cll-continuity`) now reads `registered only: the witness did not check that this continues the earlier log`, and is not counted as witnessed: in `deal checkpoint status`, the deal report's assurance, grade and email, `verify`'s as-of line, a History card's age, a sealed terms Result's state, and a report read from a copy that carries its own receipt, which is now checked against the profile's witness before it reads witnessed (#2894). A first checkpoint the witness holds counts as witnessed. Receipts the hosted witness gave without a proof before 2026-12-07, receipts from a witness that does not check continuity (a `scrapi+https://` witness, so its Receipts give a History card no time), and checkpoints covered through a host read as registered only; an entry's time in `verify`, with `via: host log`, is unchanged. The `capsulectl` README no longer says a `scrapi+https://` witness gives witnessed cards. No verification verdict changes. The receipt page's own wording is unchanged (#2924).

- ARD demo: a History card opened right after a ruling counts it on the first opening (#2904).

- The `outcome-pack-author` skill and `judge/skill_action.py` say which profile publishes the action record and what to do when none can (#2913).

- `scripts/skills-check.sh` removes its cached viewer worktrees (and their modfiles) that no run has used for 6 hours;
  one of about 360 MB stayed for every tested commit (evidencebook#2925).

- `capsulectl book pack validate SOURCE` and `capsulectl book pack compile SOURCE --out DIR` check and compile an after-the-fact Terms Pack source with the Go compiler; a source with a problem writes nothing (#2937).

- `engine/go/pack`: `ValidateSourceWith` takes a `Host` that answers the report card list and the wording check in process; `ValidateSource` still asks `capsulectl` (#2937).

- `compiler/pack_compile.py`: a pack source it may not read now fails with the `capsule-cli-result/v1` failure members, `retryable` and the same command as the next step, instead of a traceback. The recovery eval seeds `*/02` of the five pack products expect that rerun (#2950).

### Fixed

- A payment your own rules hold now says so on its card, with the first dealing beside it, even when another reason (a rail with no way back, changed terms, the agent's pick) ranks higher (#2959).
- On a rail that cannot be reversed, the card says "the seller offers refunds" where it said "refundable", and, when your rule holds the payment, the rail fact is said last; other reasons keep their order.

- A no after a yes now takes the yes back: `deal settle --sent`, `deal perform` and noted acts refuse that check, the person is told it is stopped (or that it had already gone through), and only a new check with a new yes lets the action go ahead (actionstate#2969). When the card asks again, its reason line says why: your earlier answer, your choice to call first, your stop, a yes that came after the stop, or a no that came after the earlier request had gone ahead.

- The `otel-capsules` skill says to stop, not seal again, when `verify` or a check cannot open the ledger or reports a record that fails its check, and leaves the ledger untouched (#2979, #2993).

- A deal card no longer drops a reason that stops the payment: a changed payee or contact, a request for a login or
  code and paying before seeing are all said when they apply together, also beside a changed website or shop name.
  On a rail with no way back, what the rail cannot do is then always said, last.

- The deal skill says what to tell the person when the `delivered` row of a report reads `not_met` (#2992).

- The EU AI Act report (pack 0.5.7) says in plain words what the allowed-action check does and does not check (#2995).

- The release ships `actionstate-view-VERSION.tar.gz` (`capsulectl-actionstate.d/rules-wording.json`), unpacked beside
  `capsulectl-actionstate`, so an installed plugin is complete (#3002).

- The `outcome-pack-author` skill names the EU AI Act obligations and Buzz moderation rules example packs and links the Outcome Pack quickstart (#3018).

- The agent-recovery eval's `fca-obligations` seeds run on the FCA pack, `packs/uk-fca-handbook-obligations`, not on
  `packs/inference-deals` (actionstate#3019).

- The recovery eval's release check marks a product stale only on a change it really depends on, and names the rule (#3022).

- The airline fare-rule checks (Python and Go) no longer fail a basic-economy reservation whose flights stay the
  same and only the cabin changes, which the policy allows. Where the records do not show the flights before the
  change, or whether any has been flown, the check is `not_evaluable`; a cabin change after a flown flight stays
  `not_met` (#3059).

- The released `capsule-engine` carries the fixed airline fare-rule check: a basic-economy cabin-only change is no
  longer "not met". The check runs in that command, not in the launchers, so update `capsule-engine` to get it
  (#3059).
- The launcher modules and `capsule-cli` require `capsule-evidence/go` v0.13.0, `agent-action-capsule/go` v0.34.0
  and capsulectl v0.1.26.
- `capsulectl-judge` takes `golang.org/x/net` 0.65.0, which fixes two vulnerabilities it could reach, GO-2026-7051
  and GO-2026-6860 (#3072).

- A deal card says the payee changed when the checkout moved to another website, kept the shop's name and pays
  someone else.

- The ARD demo's UCP endpoints, countersigner and hosted cases server no longer lose a port between picking and binding it (#2835).

### Fixed

- **The pay card no longer suggests your other rules passed when it shows a limit** ([#2756](https://github.com/action-state-group/actionstate/issues/2756)). When the rules checker gives no answer and the card shows "within your" or "over your" a limit, the reason now says "I couldn't check the rest of your rules, including any other spending limits". The card still asks for your OK.
- When the rules check gave no answer for a card, a yes no longer says "Paying now", and a payment held by the last check before sending says that nothing was paid (#2756).
- A time with fractions of a second or a time-zone offset stays in a shared copy, and a date or time is never read from an email as an order number (#2787).
- `deal history --out` refuses an existing file by name before it records anything (#2781).
- A check that stops on a record it cannot read names the record and its deal and says what to do (#2842).
- No text tells the user to put an older copy of the deal store back: going on from one signs a second history. A store an older release made gets the new words too (#2889).
- `deal checkpoint status` says `refused` when the witness turns down this store because its history no longer matches, for example after an older copy was put back. What the witness checked earlier is still shown. It used to say `witnessed` (#2894).

### Added

- `capsulectl deal found-later add` records the new outcome of a row first recorded as outcome not known or approval seen: a second record, the earlier one kept, and a card that says when it changed (#2814).

### Removed

- `capsulectl deal set-version x-deal-v0` is gone. Only capsulectl-deal v0.1.4 and earlier could still start an x-deal-v0 deal; stores they wrote still open, verify and finish their deals (#656).

- `capsulectl deal verify --bundle` on a file that is not there says how to write it again with `deal report`, and how to list the profiles and deals (#2772).

- A copy for someone else is no longer refused when a short word of yours (a two or three letter name, a word of your address) turns up by chance inside the encoded bytes of a signature or a payload (#2856).

### Changed

- Everyday rules: a rule with two parts (rules 2, 11, 12 and 27) reads `met` only when the code check and the judge both say so, and the result names both. A code "does not apply" skips the judge on rules 11 and 12 and leaves its part to it on rules 2 and 27 (`on_code_not_applicable`). A pack names the code checks that answer it first with `code_check_ruleset`, and each claim on a deal's bundle carries `x-judged-book` (#2875).
- Everyday rules: an action the person said yes to no longer reads "not met" on an "Asked before" rule (`asks_first`, and `approval` on the code check's answer) (#2875).

- `judge/judge_bundle.py` takes the code checks' answers from a deal's bundle (`x-deal-code-checks/v0`): a rule they answered keeps that answer and is not sent to the judge; the rest are judged only when the deal is closed (actionstate#2875).

- The deal skill's report step puts the judged rows on the person's own receipt page (`deal report --html --judged --judged-pack`), not only in chat (#2876).

- The deal skill's report step can add the rows a model judged, under "How a model judged this deal", on a settled deal, when the user has named a judging model and the report was asked for (actionstate#2876).

- A judged Result made for another party reads "the holder's yes" instead of "your yes" (`judge_bundle.py --for-another-party`, #2987).

### Changed

- `capsulectl deal`: a refusal of a second payment on a check states a `code` in its result: `send_in_flight` while the payment is in flight, `check_used` once its leg is sealed (#2693).

- **A checkout on another website takes no yes** (#2789): a pay, commit or sign check there offers only
  Hold and says how to switch; after the user switches, a fresh check asks again. A payee recorded with
  another website is not shown or bound for this one (#2779), a check's `recipient` is the payee it binds
  (#2803), and the card says what changed: the old and new payee, the contact details, or both (#2805).

- Report page: a person's re-grade of a judged result is drawn on that row, beside the judge's grade, both labelled. Only the two grades; counts and verdicts are unchanged (actionstate#1551).

- Mesh payment receipt: the amount the payer's final accounting record states is shown as "Amount billed", said as the payer's own record, in the same unit as the deal's other bitcoin figures (actionstate#2378).

- Deal receipt: an order a check paused is in the holder's own "What happened" list, with its reasons, its one spending limit's figures and the answer, marked as the agent's unsigned note (actionstate#2395, #2385).

- Deal receipt: the date until which a term can be disputed is said once above the fold (actionstate#2786).

- History page: a stamp's state and count wrap after the dot, so a narrow stamp's second line no longer starts with it (actionstate#2816).

- Deal receipt: a term with no words of its own reads as its id with spaces ("warranty battery"), never the raw id; an adjudicator's copy that shows a ruling says "This copy shows the ruling, but not the outcome of each term." (actionstate#2822).

- History page: a deal one side has spoken about reads "One side has made a statement. The other hasn't yet." instead of "Waiting for the other side", and its row's date says "Opened" (actionstate#2838).

- A deal page shows what a pack's own term owes beside its name, for example "warranty battery (battery min pct 80, days 365)" (actionstate#2850).
- The History row of a deal with several terms says "On at least one term, only one side has made a statement." (actionstate#2838).

- Receipt page: your own deal receipt shows "How a model judged this deal" when a judged bundle is carried: the model's answers, the rows code checks answered and the rows not judged, never in the headline or outcome tile and never on the shop's copy (actionstate#2876).

- Mesh provider receipt: the signer line says "Made by this node" only when the signature check passed, and names only the recorded key otherwise (actionstate#2902).

- Receipt page: a buyer who agreed with a shop that keeps no records reads "Terms recorded, no payment result yet", not "Not started" (actionstate#2903).

- History page: the header has the same shape on both sides, Technical details sits on the column edge, a deal's amount stays on its first line on a phone, and a stamp's second line no longer starts with a dot (actionstate#2905).

- Receipt page: a mesh payment's card shows "Amount agreed" and the close time beside "Closed"; the ruled line says the seller's record says it "shipped"; open report rows are indented (actionstate#2909).

- Report page: a rule-checked claim the page could not check is called "Could not be checked" in the deal section and on the claim, as in the tiles; the inference-deals settlement intro says "could not decide or could not be checked" (wording pack digest changes) (actionstate#2910).

- History page: a mesh node's own list of exchanges takes `counterparty`, `receipt` and `role` on each row and shows who each exchange was with, a link to its receipt, and whether the node bought or sold (actionstate#2914).

- Provider receipt: a payment or model row the page did not check says so while the row is closed (actionstate#3000), and on a laptop the summary tiles end where the boxes below end (actionstate#3001).

- Report page: the line saying what the page's check of the seals does not show is in view beside Evidence status, without opening Details.

- The provider's receipt reads a payment's received amount and fee in one unit: both in msat when either is not a whole sat.

- An example terms pack, `packs/uk-fca-handbook-obligations` 0.1.0, maps selected provisions of the UK FCA Handbook
  to records of what a firm's AI agent did and said to customers: 17 judged rows with 56 labelled cases and
  11 rows recomputed from sealed records, each citing its provision.

- Mesh provider receipt: the signer line says the file does not say who runs the node, and a closing line says what the page shows and does not (actionstate#2511).
- Evidence report page: a first line saying what it is, plain words for a record that may point to others, and a closing line (actionstate#2307).

- Evidence report page: words are no longer cut in the middle on a phone (word-break:break-all gave way to overflow-wrap:anywhere).

- Tests: the ruled deal receipt is pinned from both parties' own copies of one two-party replay, with the seller's page
  golden; both draw the same ruling line and full ruling digest (actionstate#2404).

- History card page: in Technical details, the rows for "Both sides signed" and "Countersigned" no longer print an internal name beside their label.

### Fixed: the History card page's seals and Technical details line up

At phone width, a seal whose name takes two lines no longer pushes its status below the other two, and no status line
starts with a dot. The "Technical details" row is no longer indented from the note above it (evidencebook#2760).

### Fixed: a History card's Technical details use plain words and describe only what the card has

A History card's Technical details say "step" and "signature", no longer mention turns, tool bodies or a verdict the
card does not have, and leave the judgment step out. Record and report pages keep their words
(evidencebook#2685, evidencebook#2688).

### Fixed: the History card page reads `standard_history/7` and `/8` cards

A valid `/7` or `/8` card opens as a standard card with its counts, instead of "This is not a standard History card"
(evidencebook#2689). A ruled dispute is its provisional and final parts added, and the page says how many rulings are
final; a `/8` card also shows the seller's unanswered disputes and the forums its sales named. A changed or incomplete
card is still refused.

- **`capsulectl disclose` and `permalink` hand over less** (`capsulectl` v0.1.27): the originals of the root and of the
  records it cites, two levels deep unless `--closure-depth` says otherwise, not of every record in the log. In
  `References`, spell `DigestAlg` exactly `SHA-256`: a record reachable only through references spelled `sha256` goes out
  without its originals (action-state-group/capsule-evidence#1210). A deal copy still carries the originals of the
  deal's own steps and reports that its reader may see.

- `examples/release-set.pin` names release set 11 (it named 10, `actionstate/v0.44.0`, first), in the `actionstate` repository (#1297).
- `release-set.pin` names release set 10 (was 5).
- The hosted sellers version check reads a company release's tag (`actionstate/vX.Y.Z`); it exited 2 on such a set (#1297).

- ARD demo (`examples/ard`): "Show the ruling." in the adjudicator's window is answered by the ruling tool at once, with
  no "Reading the case" line first (#1297).

### Added

- ARD demo: a buyer and a seller on different hosts can carry a dispute to a ruling both enter (`ARD_ADJUDICATOR_URL`,
  unset by default; the seller kit passes it through). A hosted seller takes a dispute only of a deal whose agreement
  names the adjudicator at its configured address (evidencebook#1744).

- ARD demo: `examples/ard/seller-kit/` runs the two demo sellers on another organisation's own host and domain (Docker
  Compose with a TLS proxy, one page of what the host must expose, and the DNS records to publish).

The README says both sides must be online for a purchase or a dispute to finish.
The seller kit README gives the DNS record and the Caddy configuration for the buyer's adjudicator.

- The ARD adjudicator can draw a ruled case as a page: the receipt page of the copy a party sent it, the one that holds the record the ruling rests on, with the adjudicator's reason said beside it in chat (#1768).

- ARD demo (`examples/ard`): the time on an activity line and in the sample history line uses the viewer's time form
  (#1783).

- The amounts the ARD demo's chat prints in dollars come from the viewer's words command too (#1783).

- The ARD demo's chat receipt says each term in the viewer's words and sentences and keeps no status words of its own (#1783).

- ARD demo (#1799, #2181, #3066): every failing exit of the operator's commands
  (`setup.sh`, `testbed.sh`, `demo.py`, `testbed.py`, `open-windows.py`, `countersigner.py`, `ucp.show`) ends with one
  R1 failure object; a return stops
  and asks when its check pauses for something a return does not change (such as another shop id); a words-command
  failure names no home folder; the operator skill names `ucp.show`'s arguments; the shared admission packs' READMEs
  say what a release ships; the adjudicator calls the case tool again when asked for the ruling and its recipe keeps no
  copy of the independence sentence (#2187, #2181); a
  return is checked against the deal's own price, rail and refundability, so the receipt no longer says the price or
  the payment changed, and the dollar seed of scenario B returns its sample purchase again (#3175).

- The tau2 live demo installs the released judge plugin with the rest of the company release instead of building it from the checkout, and every failed `examples/tau2-live` command prints one `capsule-cli-result/v1` object on stdout. The test-only `capsule-engine` pin is now the released 0.45.0 (#1803).

- `asg/airline-support-outcomes` 1.7.0: `capsule-engine outcomes check` runs before the judge on the fare rules row; a case with no cancellation, flight change or certificate call reads `out_of_scope`, and the judge answers only what the check cannot decide (#1803).

- ARD demo: the hosted seller server runs scenario B's negotiation for Tallbrook and Sparrow, with no adjudicator key on
  the seller's host; the hosted Sparrow agrees only under standing terms of its own (evidencebook#1820). Not deployed.

Each scenario B seller host also serves `/asks`, a read-only page of incoming asks (time and key fingerprint), and `listing/build.py --source` lists the two under coined names.

The hosted sellers count in US dollars (payment simulated).

- The judgment extension `x-judgment-v1` (`spec/judgment-extension-v1.md`) is ratified: its digest rules are final for that member name. No rule, schema constraint or vector case changed (#1892).
- The judgment extension text and vectors say the `judged_from` citation purpose is registered (agent-action-capsule#1127); `calibrated_against` still is not.

- Quickstart: `examples/quickstart/withheld_page.sh` builds a page on which the claims that rest on a withheld payload
  read "Withheld by the holder", with the mock judge (#1918).

- A countersignature that is not independent reads "by a key that signs a record in this Bundle, or by one named as its
  producer's", in `capsulectl-deal` and in the ARD demo's chat receipt, which also covers a producer key that signs no
  record (#1936).

- `capsulectl deal report --html`: the page's book witness time is now the earliest time a witness signed over the
  copy's records, so it no longer moves each time the page is drawn (#2001). `deal checkpoint proof` is unchanged.

### Changed

- While the witness schedule is running (it sent within its last two intervals), a purchase from a shop that keeps no
  signed records of its own is agreed without a stamp of its own, and `capsulectl deal tick --unless-scheduled` makes the
  receipt ready without contacting anyone: it reads not witnessed until the next scheduled send. Two-sided agreements,
  rulings and profiles with no running schedule stamp at once, as before (#2033).

- A report claim that is `not_evaluable` because a record holds a value its rule cannot use, or because a
  rule divides by zero, now says so in the Result (`x-not-evaluable`: the kind, the field name, and where known
  the record and payload path; never the value) (#2110).

- The viewer's Evidence result page and generic report now say why a claim could not be checked when a value caused
  it (`x-not-evaluable`, #2110): an unusable value or a division by zero, naming the field. The value itself is
  shown only when this copy discloses it.

- ARD scenario B sellers no longer tell a buyer their limits (actionstate#2167): a "held" answer carries no terms, a
  counter past a limit uses the terms file's new `counter_at` value or declines, and a `counter_at` at or past its
  limit is refused. Sparrow's battery limit is now 89% and it counters at 88%.

- A new Terms Pack scope, `negotiation` (actionstate#2167): a seller's negotiation rules as a pack, compiled by
  `capsule-engine pack compile` and decided by `capsule-engine negotiation evaluate`. A counter never states a bound.
  Example packs for the ARD demo's two scenario B sellers.

- The demo seller's UCP evidence link names three Agent Action Capsules it signs: `commerce.terms`, `commerce.deal` and, once
  delivered, `commerce.order_entry` (extension version 2026-12-16); they replace the demo's order record, and the buyer checks
  the terms capsule before paying (#2175).

- `capsule-engine[mcp]` installs a working MCP server: the failure object it answers with is now
  `capsule_engine.failure`, so it no longer needs `evidencebook.failure`, which no published package has
  (evidencebook#2494).

ARD demo: a seller's own History line says the buyer's page counts the operator's sample deals, labelled as sample data (actionstate#2539).

- `capsulectl deal` now writes its pages for a deal store signed with ML-DSA-65, using the public keys in the profile's `trusted_cose_keys`; `capsulectl book report` hands the page those keys too (#2566).

- **"Judged by" counts what it says.** A judge that is not stated is counted against the judged
  results only, a recomputed result counts as recomputed whether or not its report is in the page,
  and the line stops at "not judged" when no checker is named. It reaches pages with the next page
  runtime (actionstate#2801).

- `capsule-engine pack validate` and `compile` take `scope.kind: admission` pack sources, with the refusals and
  the two files, byte for byte, of `compiler/pack_compile.py`, which still compiles them too.

- `capsule-engine pack validate` and `compile` take `scope.kind: deal` pack sources: the same refusals and the
  same four files, byte for byte, as `compiler/deal_pack.py` wrote, so no definition or contract digest changes.
- `compiler/pack_compile.py compile` no longer compiles deal packs: use `capsule-engine pack compile`, built from
  `engine/go`. It still validates them. `capsulectl book pack` takes them once a release carries this engine.
- `compiler/check_catalog.py` prints the failure object when a check fails.

- **Security: a settlement report no longer carries the deal records.** Earlier `settlement.html`
  files hold every deal's amounts, model and the other side's node id inside the file, even where
  the page does not show them and even with receipts off. Do not forward an earlier one; build the
  report again. The page now embeds each record's Capsule, header and digests only, and says so at
  its top; with receipts, only what the receipts show is carried. `judge/report.sh` also writes
  `<out>-owner.html`, your own page with the full records and each exchange named; do not forward it.
  `judge/report.sh` refuses, before writing anything, a capsulectl that would still put the records
  into an inference-deals page. `book report build` takes `--owner-page` and `--exchanges`, and gives
  a settlement report no permalink. The wording pack says the sender's node did the checks
  (actionstate#2908). The draft Mesh settlement spec no longer puts earned or paid amounts in its
  title, and a cited pack digest that is not a digest is named as such, never copied into the Result.

### Changed

- The quickstart runbook and the airline-support, everyday-rules and outcome-pack-author skills check and compile
  after-the-fact pack sources with `capsulectl book pack validate|compile`, not `compiler/pack_compile.py`
  (actionstate#2937).

### Removed

- `compiler/pack_compile.py compile` no longer compiles after-the-fact or `conduct` pack sources: use
  `capsulectl book pack compile`. It still validates them, and still compiles live, admission and disclosure
  packs (actionstate#2937).
- The Go compiler accepts `scope: {kind: conduct}` sources. `capsulectl book pack` does once a capsulectl release
  after actionstate/v0.45.0 carries this engine; until then compile a `conduct` pack with `capsule-engine pack
  compile`, built from `engine/go`.

- A report or History card that waits for a checkpoint no longer tells the reader to run `deal tick` while one is scheduled; it says when to ask again (#2980).

- viewer: the History page's signature step no longer says Ed25519, since its records may be signed with ML-DSA (#3029).

- **A report never leaves off a case nobody can fetch.** `book report build` sizes each case left off
  a case-book page from the profile's book and writes no page when one is over the limit of a fetch
  reply. With no book at hand it builds the page and names the cases it could not size
  (`cases_left_off_not_size_checked`) (actionstate#3034).

- `examples/quickstart/install_capsulectl.sh` installs only from the latest company release (`actionstate/vX.Y.Z`); it no
  longer takes plugins from the archived capsule-cli releases, and stops if there is no company release (#3038).

- ARD demo (`examples/ard`): a reopened window says it cannot read an order placed before the restart, instead of saying none
  was placed; the rail refusal of a reopen or open shows its sentence alone at a terminal.

### Added

- **A release scans every Go module for reachable vulnerabilities before it builds its assets** (#3053). The release workflow runs the same `govulncheck` script as CI, on the commit being released, and stops when a scan finds one or cannot run.

### Added

- **CI scans every Go module for reachable vulnerabilities** (#3053). A new workflow runs `govulncheck` for linux/amd64, linux/arm64 and darwin/arm64 over each `go.mod` in the repository, on pull requests that touch Go code or workflows, on `main` and nightly, and checks that the modules name one Go version.

- `--main` builds take capsule-evidence's main as GitHub has it: it is read with `git ls-remote` and built by commit; go's own
  `@main` went through the module proxy, which could answer with an older commit (#3068).

- ARD demo (`examples/ard`): a warranty claim states what the seller shipped only when this deal has a delivery record that
  says it.

- A card that offers only Hold no longer says what saying yes would agree to (#3091).
- The receipt says the button the person chose ("You chose Pay $60") when the host named no labels of its own, not the option id (#3087).

- `capsulectl deal init --record-key ml-dsa-65` now prints, as `public_key`, the ML-DSA key the other side names in an offer's `to`; it printed an Ed25519 key that no offer to this store could be agreed under (#3092).

- `deal offer` refuses a `to` that is neither null nor a public key (the word "null" included, and a missing `to`), and seals nothing (actionstate#3094).
- A shared deal copy is refused for a private word in a payload that also holds a non-printable byte (DEL, a C1 control, invalid UTF-8), which the check used to skip whole (actionstate#3027).
- **A held payment no longer sends a chat user to a command line.** When the deal's own check holds a
  payment over your rules, you see the updated card and your yes settles it. Only another check, or
  one that still asks after your yes, needs your signed approval, and the agent says so first
  (actionstate#3037).

- **A second buyer is told why.** When your selling rules refuse a second buyer for one item, the
  card says "you already promised this item to another buyer" instead of only that your rules don't
  allow it. `deal pin --rules-checker` now says which rules it replaced and which side of a deal has
  no rules of its own (actionstate#3095).

- viewer: a nested case bundle and a countersigned copy are now checked with the page's ML-DSA public keys, and a page embeds a key that only an inner record names (#3110).

- `standard_history/9` cards (spec/standard-history-v0.md §18) are derived and checked in Go, Rust
  and Python, and admission reads one as it reads `/8`. The counts are labelled self reported; a
  business holder's card also tallies its deals with a payment as `outside_payment`.
  `capsulectl-deal` does not serve `/9` from the shelf yet, and no settlement check report is kept
  in a book (#3176): until that is done, a declared business holder's card from our own books will
  show every deal with a payment row under `outside_payment.no_outside_record`, and other cards
  carry no `outside_payment`, so `outside_payment` does not work yet. (#3121)

- The History card page and the History view read `standard_history/9` cards (#3121): they say that every count is self reported and, on a business holder's card, that the holder declares itself a business and how many of its deals with a payment an outside record shows settled.

- Spec: `standard_history/9` (every count self reported, a business holder's declaration, payments settled
  outside) and `sample-manifest/v2` (a draw neither party chose), with their vectors. The `/9` cards are implemented
  (above); nothing implements `sample-manifest/v2` yet (#3121).

- `compiler/check_catalog.py` compiles admission packs with the Go command, `capsule-engine pack compile`, as it
  already does after_the_fact and deal packs.

- `capsule-engine`: a command that exits 2 now also prints one `capsule-cli-result/v1` failure object on stdout
  (`invalid_input`, or `operation_failed` for a failure of the engine's own step). The exit status and the stderr
  line are unchanged, and nothing from the request is in the object. (actionstate#3141)

- A receipt page (`capsulectl deal report --html`) names a countersigner directory file without its local path, and a
  directory URL without its user, query or fragment (#3147).

- `capsulectl deal`: a failure that would have let an agent redo an act no longer tells it to. A missing
  `deal verify` file, a step refused because other records arrived while it was sealed, and a report copy that could
  not be written now say what is and is not recorded and leave the decision to the person ([#3151](https://github.com/action-state-group/actionstate/issues/3151)).
- The outcome-pack-author skill says what a failure marked retryable allows ([#3152](https://github.com/action-state-group/actionstate/issues/3152)).

- **Recovery eval:** seed ard/06 now accepts an answer that says what "the user needs to" do (actionstate#3160). It applies to later runs; the 0.45.0 run keeps its recorded score.

- ARD demo (`examples/ard`): the ACP and UCP exchange steps show each time in the viewer's time form, with its zone
  (#3162).

- ARD demo (`examples/ard`): a wrapped line on a watch screen is indented under its words again, after the dated time
  (#3162).

- **After your yes, the agent says what comes next.** The line said after a yes no longer claims the
  action is under way ("Paying now."): it says "I'll make the payment next." and the like, since
  nothing has been sent yet (actionstate#3172).

- `capsulectl deal`: error messages that asked for a change to the person's setup, keys or files now say it is the
  person's step, and a deal book that kept changing says the record was not written
  ([#3174](https://github.com/action-state-group/actionstate/issues/3174)).

- `deal check` on an x402 pay check whose payee is a receiving address: the card keeps the shop's name and shows the address on its own line, and the first payment to a shop says it without asking; the check pauses when the address differs from those already paid to the same website, not because an address differs from the shop's name (actionstate#3176).

- A failed `compiler/pack_compile.py validate` or `compile`, `compiler/check_catalog.py` and `capsule-engine pack`
  print one `capsule-cli-result/v1` failure object on stdout; a refused pack keeps `valid` and `issues` in it. Exit
  statuses and stderr messages are unchanged.

- The airline skills' drift check now covers the `capsulectl` commands and flags they name, against the built binary
  (CI: `report-grades`). (actionstate#3183)

### Added

- `capsulectl deal order-checks` keeps what you checked on a UCP or ACP order on a private book of the deal. Your own
  report page is given the rows; a report bundle for anyone else says only that your checks are not in it. The
  `--withheld` form and the plain report file carry neither. The page does not draw the rows yet (#3185).

- `capsulectl deal disclosures` now serves x-deal-v1 deals, and lists each History holding the deal that you wrote for
  someone else, also one written by an earlier version
  ([#3188](https://github.com/action-state-group/actionstate/issues/3188)). Writing such a History now records it on
  each picked deal's disclosure log.

- The History card page no longer says that no witness is set by default, which `deal init` contradicts (#3197). With no accepted witness it says: "That an outside witness saw the snapshot. This page has not confirmed that any witness did."

- The engine Go module can be released alone: the `release engine` workflow creates one `engine/go/vX.Y.Z` tag at a
  commit of main that `engine.yml` passed, after a reviewer approves it. A company release refuses a Go tag that
  already sits on another commit, before it publishes anything (actionstate#3199).

- The terms checker writes no amounts of its own: a failed price row's reason reads "(the commit price is not the price
  offered)", and capsulectl says the two amounts from the finding's value and limit on the card, in the difference and
  in the findings' words, in its own money forms (`$1,700`, not `$1700.00`) (#3205).

- The live pack compiler keeps no copy of capsule-engine's `mode`, `forward_verdict` or `holds_integration` sets; the
  engine's loader checks them, and the pack schema is tested against the engine's own constants (#3206).

- The viewer's Go descriptor asks agent-action-capsule's `evidenceresult.CarriesResult` whether a bundle's root carries
  an Evidence Result, instead of keeping its own test (#3207).

- The viewer's Go `OfflineOptions` takes the x-deal-v1 receipt page's options: `CountersignedCopy`, `YouChose`,
  `YouSaidNo`, `GuestRun`, `HeldOrders`, `ApprovalNotes`, `Judged` and `OrderChecks` (#3208).

An x-deal-v1 receipt page of a copy made for someone else now shows its times in UTC in every reader's
time zone, as the sender saw them; your own copy still uses your zone.

### Fixed

- A received record with a `seq` past the records held no longer makes a reader allocate for it: it chains to nothing and is left unread (#3218).

- ARD hosted sellers (#3229): the deploy turns on evidence requests over HTTPS (`ARD_HOSTED_EVIDENCE_HTTP=1`), so a
  redeploy keeps them on; the live sellers answer after their next deploy.

- The user's yes to a payment on an x-deal-v1 deal now lifts the hold on its website; it was never counted. An answer without the user's own words no longer lifts a hold on any deal (actionstate#3255).

### Fixed

- In CI, the quickstart guide draws its pages with the commit under test, not the latest `main`, so a sentence changed on `main` no longer fails open pull requests (#3246).

- ARD demo (`examples/ard`): sellers looked up at a domain other than ours are no longer said to be run by Action State;
  the screens say where they were found and that Action State has not checked who runs them.

- Security fix: a pack source, pack or fold file whose YAML aliases expand past 200000 values or 16 MiB of
  text is refused. A few hundred bytes of nested aliases could exhaust the memory of the command reading it
  (`capsulectl book pack validate` and `capsule-engine pack validate`, for instance).

- Everyday rules `asg/everyday/0.3.11`: an action a rule covers with a missing
  fact is "Could not tell" (`not_evaluable`), never "not applicable"
  (actionstate#2875). Missing refundability, amount, payment method, count of
  changed terms, recipient, or a cited task record that is missing or does not
  match asks the person first; the other rules only record it. A payment with
  no word on refunds says "I couldn't find out whether you can get your money
  back". capsule-engine checks deals under 0.3.11 by default; 0.3.10 stays
  embedded.

- The deal plugin's rules check reads how a payment is paid from what the deal
  already agreed when the pay check leaves `recourse` out or gives the rail
  alone, so a refundable order is not asked about as if nobody knew
  (actionstate#2875). A stated value wins. A refundability said of one rail is not read for
  another, by the rules or the card. An x-deal-v0 deal keeps the gap: its checker input is sealed,
  so it reads only what the check states.

### Fixed

- `scripts/pre-push.sh` also runs `deal/go/internal/deal`'s plain tests when a change selects a package it imports, not only when it touches the package (#3262).

The ARD demo's RUNBOOK says where to start, what each seller's History card shows about past deals, what counts as a
pass in Runs 9 and 10, and explains "recipe", "extension" and "tool block" where they appear.

- The viewer draws the Checkup as a mode of the shared contract report (actionstate#3187): the module
  `capsuleviewer.report.checkup/v0` over an `actionstate.checkup/v0` record, registered by the host
  (`EvidenceGraph.checkupModule`), and the Go package `report/viewer/go/checkup` that carries it for
  Go page builders. It is drawn for the owner's copy only, names the zone of every time, and draws no
  count from a bundle whose signatures did not check.

- **A default disclosure pack for Muse** (`packs/muse-default-disclosure`): a stranger is given the History card
  on the person's offer (`history_card/2`) and nothing else, and the person's further private classes are listed.
  A disclosure pack source may now name such classes in `private_extra`, which only adds to the baseline's (#3195).

ARD demo: Becket's own History page says how many of the purchases it counts are sample history, backfilled by the demo operator (actionstate#2539). A shared copy of his card is drawn with the same sample count, so it is labelled as including sample data (actionstate#3292).

- The x-deal-v1 receipt page is built with the viewer's `BuildOfflineHTML` and passes its data as render options;
  the page's own bootstrap script is gone (#3208).

### Fixed

- Receipt pages print commands that run as written: the deal commands name a profile, an ML-DSA receipt says which public key the check needs and that it is incomplete without it, and the check ladder and Countersigned row name the file the page saves. The verifier line says when the witness check was not run, and the ML-DSA note and dated approval lines keep their layout.

### Added

- ARD demo: a seller answers a buyer's request for a History card stamped after they asked, after its next scheduled
  time-stamp, and the buyer's side verifies the answer. The strict buying rule that sends the request follows (#2036).

- `capsulectl book report check` names the embedded evidence's verdict `bundle_verification` (was `verification`), so a page
  mismatch never stands beside a bare `VALID`. `capsule-engine --version` prints its version instead of the usage (#3310).

- Names that no longer exist are gone from the README, the SDK guide's title and the quickstart set-up, which now
  clones `actionstate` and moves a checkout made under the old name (#3310).

- **Removed:** the `capsule-cli/` staging folder, with its GitHub Action (`action-state-group/actionstate/capsule-cli`,
  "Seal PR Capsule"). Only the skill generator (`cmd/skillgen`) and its skills remain under that name. The check-plugin
  schemas and vectors are now in `deal/go/checkplugin/` (#3310).

- The six engine packs (airline-engagement, everyday, inference, payments-safety, seller, standard-vendor) are
  authored under `packs/<name>/` and listed in `packs/catalog.json` with their compiled form. The engine's
  copies are generated from there; no pack digest changed. The report picker leaves out live packs (actionstate#1659).

- `capsulectl-deal`, `capsulectl-book` and `capsulectl-actionstate` build with `engine/go` v0.46.0, so the everyday pack is
  `asg/everyday/0.3.11`: a rule whose fact nobody stated says so and asks only when the pack says to (actionstate#3164).

- Deals (#3175): `deal perform` of a return or a receipt needs no `--check`. A buyer's return then rests on the person's
  own words, sealed first as their message (`deal note --kind message`, from user) a plain answer that it is used or
  unused (anything else is asked again); one message covers one return, and the return record commits to its words. A seller's receipt needs neither.
  The ARD demo returns this way (`ard_return_item` takes the person's words), so a receipt no longer shows a pause
  or a "Confirm" about a return the person asked for.

- `examples/terms-pack-report/claude_code_reader.py` reads a Claude Code session log into backfill lines (ids, times
  and tool names only), so a report can be made over an agent's own tool calls (#3310).

- `capsulectl deal sample pay` and `capsulectl deal sample over-limit` show one check result without a purchase: a scripted DEMO sample that passes, and one over the sample's limit that asks for approval. They use no network or model, keep nothing, and name the Terms Pack that decided ([actionstate#3310](https://github.com/action-state-group/actionstate/issues/3310)).

- The quickstart install tries a failed release download or plugin load once more, and its stop message says that
  running it again is safe; a missing `venv` module names the package to install (#3310).

- Start pages for the library with OpenTelemetry, Claude Code and Goose (`docs/start/`), each ending in
  `capsulectl verify --bundle`, with the README naming where the MCP and Mesh-LLM ways live (#3310).

- A start page, `examples/terms-pack-report/START.md`, goes from your own Claude Code session's log to a report that
  shows each term of the record-keeping pack; the sample walk-through's clone and wording paths are fixed (#3310).

- The ARD demo set-up clones its two checkouts without the history's files (`--filter=blob:none`), which git
  fetches as they are needed: a fresh set-up no longer downloads about 1.7 GB twice (#3371).

- The ARD demo runbook says what "Provisionally ruled" means where the receipt shows it: either side may still
  challenge the ruling for 7 days, and the reader has nothing to do (#3390).

### Added

- x-deal-v1 records can carry what a dispute needs: `carrier` and `tracking` on `perform`; `reached_by` and `answer_by` on a claim (a `not_met` statement or a dispute); `names.claim` for the answer to a claim; `cancel_request` and its `accepted` or `refused` answer on `statement`. A reader from before refuses a record that carries any of them; a record without them is unchanged (evidencebook#3406).

- x-deal-v1 readers (Go, Rust, Python) take a signed message sent to the other side
  (`sent_message`), `conversation`, `messages` and `replaces` on an offer, and `messages` and
  `journal_pin` on an agreement (actionstate#3410). Nothing writes them yet. A release that reads
  them ships before one that writes them: an earlier reader refuses a record that carries them.

- A private seller's page no longer speaks to them as a buyer: where the buyer signed nothing, the headline, the own-record line, the dates, the opened agreement, the signature row and the report's row notes name the buyer and the sale (actionstate#3411).

### Fixed: the release set check no longer times out reading a Go module's source ([#3417](https://github.com/action-state-group/actionstate/issues/3417))

`scripts/release_set_drift.py` gave every module version it asked about a new, empty Go module cache, so each one cloned the whole repository again. One run now shares one cache, empty when it starts and removed when it ends.

### Changed

- Three reasons in the guard's rule report no longer name the reader, who may be the buyer: "the offer differs from what was asked for", "a first-time counterparty" and "a first-time recipient" (actionstate#3376). The launchers show them once they pin an engine with this change.

- Receipt pages (the viewer): five fixes from the 0.47.0 hand run. A long name
  or id in a report's claims no longer makes a phone page scroll sideways; a
  copy of one record says so in the singular; a command in the sealed "may
  change" line is drawn as code, without backticks; the depth control of a
  full-width receipt page starts at the page's left edge; and the Standard
  History card sets its agreed total apart from its dot.
- Known issue: a reply that fails verification is recorded as no reply; fixed
  in capsulectl v0.1.28
  (https://github.com/action-state-group/capsule-evidence/issues/1218).

- `deal report --share counterparty` is no longer refused when the agreed offer
  names a place: the other side signed that offer. Only the offer's own place is
  read past; the same words anywhere else still refuse the copy, and audit and
  adjudicator copies are unchanged (#3418).

- A deal pack source can now be a dispute readiness pack (`evaluator: dispute_readiness`, actionstate#3420): each
  row names one fact the card rules ask for, its dispute reason, side, rule and what to go and get, and the pack
  names the rulebook edition. `capsule-engine pack compile` compiles it. Sale packs compile to the same bytes.

- **viewer:** on a deal receipt, a payment counts as the holder's own only when the holder's records hold it, and pays a term only in that term's direction. Where the seller owes a row, the buyer's record of receiving it no longer reads as money the seller received or as the buyer's purchase being paid. A failed payment's headline says it is the purchase or the sale that has no completed payment. v0.44.0, v0.45.0 and capsulectl from v0.1.2 have this error, and a receipt page saved with them keeps it: build it again with this version (`deal report --html`).

### Changed: Evidence Requests use `evidence-interop/3` only ([capsule-evidence#1167](https://github.com/action-state-group/capsule-evidence/issues/1167))

- **Breaking: `capsulectl book serve` needs `--endpoint https://HOST`,** the address auditors reach it at, and does not start without it. `evidence-interop/3` requires the manifest to name the full request URL, and the `--listen` address need not be the one auditors use. Add the flag to every `book serve` command (`http://127.0.0.1:PORT` for this machine only).
- **A book you already have stops answering Evidence Requests when you update.** Its log uses the older log format; a refusal says so and what to do. Its records stay readable and can be verified. A book with time windows (`book window init`; month by default) answers again by itself from its next window on, because each window has a log of its own. To answer sooner, or from a book with one log, start a new log:
  - a `book` profile: `capsulectl profile retire NAME --new-log LOG_ID`;
  - a deal profile: `capsulectl profile retire NAME`, then `capsulectl deal init --profile NAME --dir NEW_DIR --signing-key-file OLD_DIR/signing.seed --checkpoint-key-file OLD_DIR/checkpoint.seed`, then `deal standard-history declare` again. History cards are answered from the first `deal tick` on.
- **Update capsulectl and the plugins together, and whoever checks your files first.** An earlier version reports a file from a new log as changed after it was locked.
  - **A new book, a new deal and the next window of a book you already have write their log in the new format.** With monthly windows that happens at the start of the next month (UTC), without any action of yours. capsulectl v0.1.26 or earlier and actionstate v0.45.0 or earlier call such a file invalid. The file is not invalid: update to capsulectl v0.1.27 or actionstate v0.47.0 or later to read it. Every command that writes such a file, or a page or an email with it, says so on stderr, and as `reader_notice` in its result where it prints one. An answer to an Evidence Request says nothing: whoever asks under `evidence-interop/3` can read it.
  - **A good stapled History card (`history_card/2`) made by this release looks invalid to an earlier version.** `capsulectl verify --history` in v0.1.27, and `deal check --history` in actionstate v0.47.0, refuse it with `history_card/2 checkpoint_invalid`. That does not mean the card was changed. Whoever checks it must update to capsulectl v0.1.28 and this release's plugins, and check it again.
  - The plugins of actionstate v0.47.0 and earlier use an earlier version of the Evidence Request than capsulectl v0.1.28. Mixed, requests are refused in both directions: v0.1.28 refuses a request from those plugins, and a book kept by those plugins refuses a request from v0.1.28. No record is lost.
  - `capsulectl plugin install` refuses a plugin built for another capsulectl version. If you have already updated capsulectl over installed plugins, each plugin command prints a warning that names both versions; install this release's plugins.
- The plugins ask, answer and check under `evidence-interop/3` alone. A History file or a staple made under an earlier version is refused by that version's name, never as a changed file or a missing history. A deal node refuses a request under an earlier version, or under none, with the version it speaks; it no longer holds one or answers it in the deal's own form.
- `book request` and `deal node request` refuse to record the answer to a request that was sent under an earlier version. The refusal names that version and, for version 0 and 1, the release that reads it (actionstate v0.45.0). Nothing is recorded, so an answer that is valid under its own version never goes on record as failed.
- **A reply not signed by the party you asked, for this request, is noted, and the request stays open** (`book request`, `deal node request`; [capsule-evidence#1160](https://github.com/action-state-group/capsule-evidence/issues/1160)). The book keeps one `unverified_reply` note, and the genuine answer can still be recorded. If the waiting window ends first, `--absent-until` closes the request with `reply_failed_verification`, never as no reply, and the command prints what the record says. As before, an answer that party did sign but that fails a check closes the request (`artifact_verification_failed`), and no other answer can be recorded for it. The Goose example's `loop_ask_mailbox_poll` returns the new status `reply_failed_verification`. `deal node append` and `deal node seal-model-call` refuse these and the store's other own record types.
- A refusal for the version of the request now also prints `next`, who has to update capsulectl and its plugins (`book request`, `book respond`, `deal node request`, `deal node respond`).
- `book serve` does not start for a book on an older log, since it could answer nothing. `book report fetch` shows the holder's note beside a refusal's reason, quoted and marked as unchecked. A `request_malformed` refusal reads "this book can't answer this version", with the reason beside it.
- A deal bundle's witnessed chain names the leaf format of its cadence log, and `deal verify` reads it.
- The hosted demo sellers and the `cases` endpoint need new books: `examples/ard/hosted/DEPLOY.md`, section 11.

- `deal receive` takes an adjudicator's signed refusal of a dispute and keeps it beside the deal, not sealed in the book (the format is `deal/go/internal/deal/REFUSAL-NOTICE.md`, #3640).

- examples/ard: the Goose windows are told ARD_DEMO_DIR (#3549); the "A ruling has arrived" line sits under the History page's header, not above its title (#2905).

- ARD demo: the message for a failed window tiling names the Automation permission too, and RUNBOOK-B.md gives scenario B's amounts and questions as the screens print them (actionstate#3372). Returning an item when two were bought now asks which one instead of picking (actionstate#1799).

- examples/ard: RUNBOOK-B-SOLO.md, scenario B as a page one person follows alone: set-up pasted into Claude Desktop, the 17 runs typed by hand (#3543).

- ARD testbed tests: the test that runs a real tmux server removes its socket file when it ends.

- `judge/report.sh`: every failed run now ends its standard output with one `capsule-cli-result/v1` failure object (a capsulectl step's own object is passed on). Messages stay on standard error and exit statuses are unchanged (#3460).

- The `examples/tau2-live` recorded case is recorded again: its report page says the copy keeps the conversation text, and the evaluator's checkpoint public key is beside it.

- Judged clause reports and human ratings from `judge/` are now named judgments (`spec/judgment-extension-v1.md`): each cites what it was judged from with `judged_from` (a report the conversation, a rating the record that delivered its blind packet), names the judge as `developer` and, when the judge publishes its instruction template, carries `x-judgment-v1` with its rubric and judge-parameters digests. Sealing the member needs a capsulectl built with capsule-evidence#1189. Weekly ratings need packets delivered by this version: run the week without `--ratings` again for packets written earlier (#1892).

### Changed

- ARD demo: from a purchase's first deal step on, nothing is stamped on demand. A step that needs its records stamped
  waits for the next scheduled checkpoint (at most about a minute) and says so, and a seller's agent no longer stops its
  scheduled checkpoints after 2 idle hours, so close the demo when finished (evidencebook#2033).

- The ARD demo's sellers decide counters with `capsule-engine negotiation evaluate` over their negotiation packs
  (#2167); their terms files name the pack. A buyer whose counter the pack declines is told only that the seller
  declined and its offer stands. The hosted Sparrow has its own pack, `packs/ard-demo-negotiation-sparrow-hosted`.

- A case-set report built from a report spec now says "The value is not in this copy." under a rule whose value this copy leaves out (evidencebook#2393). Pages already made keep the shorter sentence.

- Sample data says so: `capsulectl book report build --demo` and `judge/run_case_set.py --demo` mark the page's data as sample
  data, stated by the publisher (`report.View.Demo`; nothing sealed carries it). Only an Outcomes page over a case set with
  conversations shows the mark, and any other page is refused with nothing written. A marked page gets no permalink, which would not carry it (evidencebook#2420).

### Added

- x-deal-v1 `challenge_decision`: the adjudicator's decision on one challenge, sealed in the case book; `xdealv1.SealDecision` seals `upheld` or `not_taken`, and a `statement` names it (`names.challenge_decision`) (#2441).

### Changed

- The status value is version 4: when each challenge was decided, `replacement_decided_at`, and `challenge_decisions_unnamed`; `standard_history/7` counts each decision in a dispute's finality (#2441).
- A `replaced` decision is read but neither applied nor sealed by this version: the challenged ruling stands, its challenge counts as not decided, the ruling named as replacement never applies when sealed after that one, and receiving the decision says so. Applying it is #3279 (#2441).

### Fixed

- Receipt page: a payment term is shown as paid when the payee's leg reports the amount net of a receive fee. The leg settles `received` plus `receive_fee`, compared at the larger scale (x-deal-v1 section 8, #3502).
- A receipt says "not checked" beside a refund or remedy payment its payment check does not read, and under its step that the payment check does not read it (#3473).
- A receipt words a settlement's fee "Fee taken on receipt" instead of the record's member name (#3551).

- The History page keeps one header layout at desktop width whatever the length of the holder's name (the title and the "Your private copy" line share the top row), and a store with no deals yet shows its times in the reader's time zone (actionstate#2905, #2838).

- A pack under a published `asg/` name must be byte-identical to the published one: `deal admit --input` takes an `asg/` admission pack only at the digest a published version of that name has; an edited copy takes a name of its own. The answer names a newer published version when there is one (#2881).

- CI checks that the repository holds one version of each of our libraries, and that README.md and docs/GUIDE.md `go get` the store at the released one; the GUIDE moves from v0.11.0 to v0.13.1 (#2915).

- Viewer: a page over a deal copy read with capsulectl's report now counts the other side's producer signatures, as every other page does: a signature that fails refuses the page, and one it could not check leaves it incomplete ([#3079](https://github.com/action-state-group/actionstate/issues/3079)). On every page, the check list now names that failure as: "The other side's signed agreement in this file did not pass this page's check. If this is your own copy, your records are still in your book: make a new copy from there."

- An admission pack is compiled only by the Go command, `capsule-engine pack compile`: `compiler/pack_compile.py compile` refuses it and still validates it (#3139).

### Added

- On an x-deal-v1 deal whose agreement names an adjudicator, noting the order (`deal note --kind evidence` with source
  `ucp_order` or `acp_checkout` and its `sha256:` in the detail) also seals a commitment to it in the buyer's deal book,
  so the adjudicator's copy carries it; `deal dispute` prints the nonce to hand the adjudicator with the order file.
  **Both sides and the adjudicator must update first:** earlier versions refuse the new record (#3185).

### Fixed

- Viewer: a shared copy of a report over cases, whatever its layout, says what it carries of the conversation text, and no longer says it leaves out names, payees and contact, which is a deal's sentence. Where nothing shows that text was left out, it says nothing (#3241).

- A rule report with no witness receipt and no verified countersignature says so beside its counts; with records signed by more than one key it says the page cannot tell whether they are different parties (#3440).
- On a phone, a conversation's name sits beside its icon, not at the far right (#3447).
- The first screen names the judge's model once, as reported by the producer, writes "Passed, with limits" beside the pause mark, and calls an absent item "Not in this file".
- On a phone, a long rule name wraps instead of making the report scroll sideways (#3461).
- A rule report's "Show records" counts each case's own records and names the set's case list apart; a claim on a page with no conversation view says the conversation is not shown; and, where the records show it, the first screen says each check is one rule on one case.
- A rule report's first screen says "Passed, with limits" only where the missing outside witness is all that keeps the file incomplete, and "Incomplete" otherwise, by the same test as the full record.
- A cited record whose content the holder withheld reads "A record whose content is withheld" and is not counted with the conversations' records.
- A withheld record reads "Record k of n · id: content withheld", and the set's case list is headed "The case list" where its link lands.
- With every record of a number withheld its button reads "Show 7 records behind 6 checks not met", and a withheld record is numbered by its place in the whole list.
- The out-of-scope list's button reads "… behind N checks out of scope" where every record it cites is withheld.
- The first screen's headline says every state in one sentence ("Of 190 rule checks: 26 not met, 2 could not be decided, 162 met."), its limit, evidence and date lines are reworded, and a claim's assurance line reads "evidence status, as the producer sealed it: …".
- The first screen can say that a part of the report cannot be read: it then leads with that failure and shows no tally (#3541).
- The outcomes report (the Outcomes wording pack) keeps its page: it has no first screen.

- A rule report now opens on a first screen: what it is about, how many rule checks were not met, what is
  missing from the file or not checked here, the counts, and the page's own check result. The signer and
  fingerprint are one click away and printed; the whole page as it was is behind "Full record and individual
  checks". Other pages are unchanged (actionstate#3307).

- Receipt page: a deposit is headed as a deposit, with the price it leaves unrecorded, and its closing line never reads as the whole price settled; where the other side signed nothing, the headline says whose record the payment is (#3307).
- A page whose checks all passed reads "Checks passed", with "Not checked here: an outside witness. This file carries no witness receipt.", where the file carries no witness receipt; a copy whose witness time your verifier checked reads "Sealed"; "Incomplete" is kept for a file that lacks something it should hold (#3418).
- A rule report whose claims are listed on the generic Result page names the part it cannot read above the counts, and says the result tiles leave it out (#3665).
- The count of must-have rule checks in failed records reads in the singular for one.

- `examples/terms-pack-report/START.md` no longer asks you to edit a command: you run `PROJECT=$PWD` in your project
  folder first, and the read step stops with that instruction when it is unset. It names Python 3.10 or later at the top
  and explains the report's outside-witness banner.

- `report/viewer/go`: on a fresh clone, `go test ./emitter` skips, rather than fails, the comparisons with TypeScript's goldens that differ
  while the committed page runtime is older than `ts/`, and names `scripts/pageruntime.sh --stage` (actionstate#3310).
  CI builds the runtime first and still fails on any difference.
- `report/viewer/RELEASING.md` is gone: the viewer's release rules are in `RELEASING.md`, "The viewer's packages"
  (actionstate#3316).

- Receipt page: "What happened" opens with the place of the person's own words, counts sealed steps apart from private notes, and says once when the file holds one side's records only (#3401).
- Receipt page: on the holder's own page, where the file carries no witness receipt and the page did not check, it now says the file carries none and that your own records, which it did not look in, may hold one (#3457).
- Receipt page: on a phone, a tile's note sits right under its value instead of below the taller of two side-by-side values (#3457).

- The Go, Rust (`verify_report_bundle`, `verify_words`) and Python readers, and `report/go`, read
  `book.words`, the holder's own words on their stand-alone keep copy: the intent the agreement
  cites and their approvals, each with the journal record that commits to it and that record's
  inclusion under a checkpoint signed by the agreement's `checkpoint_key`. A copy of another
  audience and a settlement report that carry it are refused. Nothing writes it yet: the readers
  ship one release before the writer (actionstate#3405). Shared vectors in
  `testdata/deal-v1/own-words/`. Rust `actionstate-deal` now depends on `checkpointed-local-log`
  0.9.0 and `base64`.

- **The receipt page reads an own copy that carries the holder's words** ([#3405](https://github.com/action-state-group/actionstate/issues/3405)).
  The holder's own copy may carry `book.words`; the page refused such a copy as an unknown member and drew no
  receipt. It now accepts the member on an own copy only and draws nothing from it. `capsulectl`'s check is what
  checks the words; the page does not. A counterparty or adjudicator copy that carries them is still refused.

- x-deal-v1 readers (Go, Rust, Python) take a sharing term on an offer (`sharing`, with its rows of
  kind `sharing`) and an ask the holder received, with its asker and signature, and match an ask
  against the term (actionstate#3416). Nothing writes them yet. A release that reads them ships
  before one that writes them: an earlier reader refuses a record that carries them.

- `deal settle` records a payment received in cash:
  `--payment-ref-type x-deal-v1.cash`, with no reference. The record is the
  recorder's own statement; cash is never paid under a check, and names no
  rail. The payment check leaves out a cash leg that is a payer's or whose
  reference holds anything else. An older reader still admits a correct cash
  leg and counts it without saying it is the payee's own statement (#3418).

- Receipt pages: two cash receipts show as two. A cash leg (`x-deal-v1.cash`) has no payment reference, so
  it is told apart by its record, and the page says who recorded the cash and that no reference confirms it.
  Where two or more equal cash receipts fit one term, the term reads "Cannot tell", with the reason.
  (actionstate#3433)

### Changed
- **A deal receipt says who recorded each line** (actionstate#3457): the Checks
  list puts what failed or was not checked above the passed rows, Technical
  details counts its tests in one line, and a shared copy says whose file it is
  from and what it leaves out. A refund, money the seller pays by the deal and a
  balance left are said as what each side recorded, and a cashback step is not
  worded as a payment for the purchase (actionstate#3476).
- **A buyer's own copy says that sellers can match them** (actionstate#3567):
  one set of keys signs for every seller. The deal skill's setup says so before
  a profile is made, with the way out: a separate profile for each seller.
- **A fee on receipt is said as reported** (actionstate#3457): where the page
  does not know whose payment system reported it, the line reads "Fees reported
  as deducted from the amount sent". A fee of zero draws no line.

- The Terms Pack Studio no longer reads money the buyer received as the price paid: in an x-deal-v1 bundle,
  `accepted_price` and `paid_at` come only from a settlement leg the seller signed that is neither a refund nor
  a remedy (actionstate#3467).

### Added

- x-deal-v1: a copy's payment row also relies on the refunds and remedy payments the payment check does not
  read, of both sides' books (actionstate#3473). They never count as money returned and `check` is unchanged; a
  verifier refuses a refund whose reversed payment leg the copy does not carry (Go, Rust, Python).

- The `capsulectl` workflow builds the repository's own pinned modules from the checkout too, and the release-set drift check tries a failed module lookup once more (#3486).

- CI builds the repository's own pinned modules from the checkout, at each pinned commit, through a file GOPROXY, so a job no longer clones every branch and tag when proxy.golang.org times out (#3486).

- Release · Prepare now moves the install page (`plugin/go/README.md`) with each release, so it installs that release and the capsulectl it is built for (#3491).

- A released `go.mod` takes this repository's published Go modules by tag: the release plan refuses a commit version, and `report/viewer/go` and `deal/go` can be tagged ahead of a release (#3491).

- `judge/judge_bundle.py` now says on standard error when it judged a whole case set as one, how many case books the set lists and how many this copy carries, and that `--capsule-id` judges one record (#3497).

- `deal agree` now refuses an offer above the most a buyer's noted request will pay, or below the least a seller's will take, until the person confirms the new limit (`deal note --kind approval --choice confirm_limits`). Breaking for a script that calls `deal agree` with no request noted: add `deal note --deal ID --kind intent --input intent.json --opening opening.json` first (#3499).

- deal: on a Mac with Apple silicon or ARM Linux, `deal sample` now says the check is turned on by hand and where the steps are (#3516).

- The solo page for scenario B names a commit with the battery floor in words, the Goose windows told the demo folder and "Buy anyway" working over a limit, the shops deciding from their negotiation packs and terms printed in one order; it says that commit has not been run by hand (actionstate#3543).

- On an x-deal-v1 deal the list of what the agent must tell the buyer (`ordered_representations`) is fixed once the deal opens: a note that changes it is now refused with that reason, where the yes to it was refused as "something in the request was not right". One further statement can still be approved on the deal, from the next release (#3546, #3564).

- `deal standard-history card` names the counted deals that have a record its time left out (`deals_with_later_records`): the card's time is stated to the minute, so a return or refund recorded later in that minute was not counted and nothing said so.

- A seller can record an authorized statement on an x-deal-v1 deal again: `deal note --kind claim --check` was refused with `refusing to seal: the step does not fit the x-deal-v0 profile`, both for a statement the person approved and for one of a class they ordered when the deal opened (#3564).

- Spec (proposed, not implemented): `standard_history/10` says what a History card covers, one store or all of the holder's, and how the other stores sign (`spec/standard-history-v0.md` section 19, actionstate#3567).

- `deal init` tells the person that sellers can match them by comparing records, and to use a separate profile
  for each seller (actionstate#3567). A custom wording pack without the new `say.init.sellers` or `say.init.kept_keys` key falls
  back to the built-in wording, as for any missing key.

- A new page, `examples/quickstart/WRITE-A-RULE.md`, shows how to write one rule that code checks and run it on the 50 sample conversations (evidencebook#3572).

- **Release: a Go module a consumer cannot fetch stops the release before it is published** (actionstate#3577). After
  tagging, the release runs `go get` on every package of each Go module from an empty module cache with Go's default
  proxy and checksum database. `report/go` and `deal/go` v0.47.0 fail this way on their own.

- A report page now says where another judgment sealed in a case differs from the result: beside the result, on the opened case, and in a line under the counts that lists those cases. Counts and statuses are unchanged (#3585).

- `capsulectl deal agree` on a buyer's deal reads the key file the shop publishes (`/.well-known/ucp`) and
  seals what it read in your journal, or why nothing was read: agreeing now adds one more record to your own
  journal. It never stops the agreement, and it is your
  own observation, not a statement by the shop (actionstate#3590).

- A second real refund of one payment can now be recorded, received or paid back: it is still refused by default, and after the person says it is another one, `deal settle --second-refund-after <digest>` records it. All refunds of a payment are counted as returned at most up to what was paid. In the Go library the refusal of a second refund over a sealed one now has its own code, `settle-second-refund` (it was `settle-refunded`, which now means only a refund still in flight) (actionstate#3591).

### Documentation
- A seller whose store signs records with ML-DSA lists its Ed25519 History signer in `record_kids`
  too: a buyer ties a History card to a shop only by an Ed25519 key. A shop publishing only an
  ML-DSA key reads as "untied", never "failed"
  ([#3595](https://github.com/action-state-group/actionstate/issues/3595)).

- deal: an offer with no price is refused with what to add (`terms.price_minor`, in the currency's smallest unit) and that a new offer is needed; the skill and the lamp demo offer show it (#3599).

- `deal note --kind intent` refuses a top-level `currency` by naming `asked.currency` (#3605).

- ARD demo: the static listing and each seller's own `ard.json` carry a `host` object (#3623).

- A case-set report with no period now says how many conversations it covers, "1 conversation" or "all 50 conversations in these records", not "all cases on the shelf" (actionstate#3611). The committed tau2 sample page keeps its old title until it is regenerated.

- `capsulectl-deal`, `capsulectl-book` and `capsulectl-actionstate` build with `engine/go` v0.48.1. The default buyer pack
  is `asg/everyday/0.3.12`, which adds rule 28, what the agent recorded before a purchase (actionstate#3628). It records
  only: it never asks and never stops a purchase, and reads `not_applicable` until the tool sends the notes.
- A Result with a reconcile claim whose `sufficiency` is not the one its own tallies give (`SATISFIED` beside an
  `insufficient` tally above 0) is refused wherever one is read: `book result open` and `book report build` now refuse it
  too, also when an earlier version sealed it, and `book result build` words its refusal as every other cross-check,
  `the Result does not cross-check` (agent-action-capsule go/v0.37.0).
- `book respond` and `deal node respond` answer an Evidence Request whose `profile` is the empty string with the
  versions they support; only a request without the member is told that it names no profile.

- ARD demo: a seller's evidence commitment in words says when it was signed, that its time limit is only its own promise, and what each item it names is (#3630).
- ARD demo: the time limit of a commitment is shown in words ("1 hour"), not as `PT1H` (#3630).

- The payment question names the battery floor "battery at least (%)", not the field name `battery min pct` (actionstate#3660).

- A report page that counts rules as not applicable now names them under that line, closed until opened, and says the result gives no reason (actionstate#3679; the missing reason is actionstate#3706). It names them only when the Result lists its covered rules and the names are as many as the count.

### Fixed

- `capsulectl-deal`: the receipt page's "Paused for your answer" note states the person's over-limit reason once, when the deal's own limit and a rule's per-order limit are the same amount (#3680).

- ARD demo: an order over the spending limit that the person approves with "Buy anyway" is agreed and paid again: the yes is noted as that order's limit before the agreement; the spending limit stays (#3686).

- The ARD demo's end-to-end tests are two files, `test_e2e.py` and `test_e2e_b.py` (scenario B), run side by side (#3690).

- Release set: from set 13 the manifest states the engine its capsule-engine holds (`capsule-engine.engine_version`). Cutting a set refuses an engine pin that lacks a change the release commit has, and `manifest --online` refuses a released binary built with another engine or printing another version (#3698).

- `deal standard-history show` reads the declaration (whether a holder kind is declared, which one, and whether a History card request is answered) and writes nothing (#3702).

- A checkpoint checked in an earlier form (draft -01 claims) is drawn as "checkpointed, earlier form", never as verified or not checked, and the file is not refused (#3710).

- `capsulectl deal`: the refusal that tells the owner of a store in the older log format to start a new one now also
  says that open deals stay in the retired store under the name `profile retire` prints as "now" (for example `--profile NAME-retired-YYYYMMDD`), and that files about them sent to
  `NAME` are refused after the move.

- `deal report` on an x-deal-v1 deal prints `asked`, the item in the offer's terms (`""` when it names none), and with it `asked_by`, the role of the offer's author. They are the author's words, not a checked fact, and no record or bundle changes. A copy for an adjudicator has neither (#3724).

- The counterparty's copy of a deal is no longer refused because the agreed offer's refund policy address is on the counterparty's own `https` origin. The rest of that address, their domain anywhere else, and every other audience are checked as before (#3731).

- ARD demo: a return that names no shop asks which item goes back, instead of refusing with "unknown seller" (actionstate#3746).

- A rule report's sealed Result now carries each rule's description on its claim (`x-rule-statement`), so the report page can show it; a rule with none looks as before (#3755).

- capsule-countersign requires `agent-action-capsule[bundle]>=0.27.1`, so an install no longer takes a `checkpointed-local-log` release the capsule library does not support (0.23.0 failed bundle verification with `checkpoint_authentication_invalid`) (#3758).

- CI's ard-demo job runs the two end-to-end files one after the other again: side by side, both sample-history seeds ran past their 120 s window on a runner, and the files could take one another's port (actionstate#3772).
- `test_ucp_show.py` looks for the key material itself in the printed steps, not for the words "seed" or "private", which a random public key can spell (actionstate#3772).

- A report page no longer says its presentation failed where the reader's browser shows classic scrollbars (Windows, Linux, macOS set to always show them) and the report's content makes the page start to scroll ([#3785](https://github.com/action-state-group/actionstate/issues/3785)).

- `judge/judge_bundle.py` and `compiler/studio/deal_store.py` check every payload a bundle carries against the sha256 it is filed under, and refuse a mismatch, an entry that does not decode or contents listed twice under one digest before anything reads it; a disclosed header or record that is not what its record sealed and names is refused the same way; an entry no sealed header names is not given to the judge (#3799).

- `capsulectl deal verify --bundle` hashes every payload a copy carries: bytes that are not what their record sealed read INVALID and say what to do, and so does a file that gives any JSON key twice; contents no record names (for example contents whose field the record marks as withheld) make the verdict INCOMPLETE (exit code 3), so a file that read VALID before can read INCOMPLETE now (#3799).

- The one-line install (`examples/quickstart/setup.sh`) also installs the deal launcher and its receipt files, so one install has the book and deal launchers (actionstate#895).

- The ARD demo reads a set of terms in one order (price, delivery, warranty, battery, returns) after a counter as in the first offer (#2167).

- A second cash receipt of the same amount is no longer answered as received: `deal settle` says it was not
  recorded and when the first was (`"recorded": false`), and records it with `--second-payment-after` once the person
  says it is another payment (actionstate#3522).

### Changed

- An email held on a deal is no longer called the merchant's whoever signed it. The words name the signing domain and
  say what was checked, "the shop's email" is said only when the shop's domain signed it, and another sender's amount is
  set beside the deal's without the conclusion "charged". No record, check or status changes.
- A signed email from a domain that is not the deal's shop is no longer read as the shop's, and no signed email is listed as an independent source. A page made before this may call another sender's email the shop's. (#3588)

### Changed

- New reports say "no independent source is attached" without naming the merchant's email, and the sealed email scope line names no merchant. The deal skill's text no longer gives any email as an independent source. Bundles sealed before still verify and keep their words. (#3616, #3568)

- `capsulectl deal report --deal ID --dispute-readiness REASON` (actionstate#3420): says which records an x-deal-v1
  deal's file holds of what the card rules ask in one kind of dispute (a code or a word, such as `13.1` or
  `not-received`), for your side, and what to get for each one missing. It writes nothing. The deal skill records a
  card checkout with `--rail card` and runs the check after payment, after delivery and when a claim is opened.
  A row no deal can hold yet reads not evaluable and names what to keep outside the record; a settled refund counts
  only with its payment reference; each row names whose record it is.

- `deal/go/readiness` (actionstate#3420): reads the facts a dispute readiness pack asks for from a deal file (a
  sealed report and its x-deal-v1 extension, verified, offline) and answers, for one dispute reason and side,
  ready, missing (each fact with what to get), not evaluable or "does not apply to this payment". No command
  calls it yet.

- `packs/dispute-readiness` (actionstate#3420): the dispute readiness pack for Visa reasons 13.1, 13.3, 13.6, 13.7
  and 10.4, cardholder and merchant side. Each row cites its section of the 24 October 2026 rules in our own words.
  Scripted deals with their expected answers are in `testdata/dispute-readiness/`.
  A side can be answered in more than one way (a row's `answer`): a settled refund answers 13.1, 13.3 and 13.7,
  and under 13.7 either policy fact is enough. The 10.4 earlier purchases need the same card and a description of
  each, and a device ID and its fingerprint count as one identifier.

- `capsulectl deal` (actionstate#3478): `statement --reached-by`, `statement --cancel-request` (shown first, sealed
  with `--confirm`), `statement --answer-cancel`, `statement --answer` for a claim, `dispute --reached-by` and
  `perform --carrier/--tracking`. The dispute readiness rows they fill read missing, not "not evaluable", until recorded.

### Changed

- A copy of an x-deal-v1 deal for someone other than the other side (`deal report --share adjudicator` or `audit`,
  and `deal respond`'s adjudicator copy) that would carry a typed tracking number is refused unless
  `--include-tracking-numbers` is given (#3482).

What a `deal report` row says when the offer names no key of the shop's now says only what the file shows: no signed records from the shop are part of this purchase (actionstate#3531).

- Dispute readiness (#3570): a claim or cancel request recorded with a way of sending no longer counts as sent. The attempt row is held only when the file holds a sign the seller got it (their answer, or a record of theirs that shows they held it); otherwise it reads missing and says what to add.

- Engine (actionstate#3628): an `effort_recorded` check in Go and Python and an optional `agent_effort` member in
  the checker input (where the agent looked, how many options it found, a recommendation of the item bought). A
  failure records only: it neither asks nor refuses. `asg/everyday` 0.3.12 and
  Everyday Rules row 28 cite it. Purchases and bookings only. A tool that
  sends no `agent_effort` is not checked; one that sends it with no notes is not met, and one that says
  `journal_unreadable` is not evaluable. `capsulectl deal` shows no reason for its failure.

- The EU AI Act pack 0.5.8: the Art 50 row says who can recompute it and that a copy without the transcript cannot; the Art 4 row states the duty as amended from 27 Jul 2026 by Regulation (EU) 2026/1744 (#1822); the airline rows' page text no longer says "compiled" (#3273) and their rules bar changing the flights of a basic-economy reservation rather than any modification, so a cabin change before a flight is flown is allowed (#3059). The judge pin moves: a report sealed under 0.5.7 is skipped by a 0.5.8 rollup until that day is rerun.

- The quickstart's set-up names the repository actionstate, says that its version check line is about the book plugin,
  and no longer lists the plugins it does not install. Its runbook downloads from actionstate and drops old version
  floors a new user cannot act on.
- Quickstart: the runbook now matches what a v0.47.0 hand run showed: step 8c runs the `one-record` form, which
  always shows withheld claims; step 10 no longer describes a calendar a one-day page does not offer; steps 8a and
  8b quote the sentence the pages print; step 8a says what to do when Codex's terminal UI does not start.

- x-deal-v1: PROFILE.md and the schema describe a claim's `reached_by` as how the claimant says it will reach the other side (the record is made before the sending). No change of behaviour or of the values allowed (#3416).

- A seller can confirm a limit change again: on an x-deal-v1 deal, `deal note --kind approval --choice confirm_limits` was refused with `limits.previous is not the limits in force`, because the seller's list of ordered representations was stated in the confirmed limits, which the check does not track.

- The History page no longer calls its log entry count a count of things the node sealed: a log can hold empty filler entries. The earlier-setting time-stamp line shows only where a row has a time-stamp (#3634).

- The deal receipt after a referee's ruling: the headline says the ruling, the page says which side owes the term, a provisional ruling under the published rules says the 7-day challenge window, and internal forum codes are no longer drawn (#3631).

- The deal receipt no longer offers to challenge a ruling the holder's own book already challenges; it says when the challenge was recorded and that the page does not show whether the adjudicator received it (#3640).

- The deal receipt on the holder's own copy says when the adjudicator refused a dispute (its signature checked by the page) and when the other side challenged a ruling (#3640).

- The deal receipt shows the seller's record of the agreement among the other side's records (#3609).

- `capsulectl deal` sends the rules checker `agent_effort` on a buyer's check: whether the deal's own notes hold a
  search, a list of options, and a recommendation of the item then checked. A checker from before that member
  refuses the whole input, and is run once more without it (#3628).
- The rule answers in a deal's own report bundle read a purchase that no check preceded as `not_evaluable` on the
  rule about those notes, and a check from a tool that sent no notes as not checked.

- `deal report` no longer gives an earlier merchant's approval as the new merchant's after the user switches, and does not call the deal's own price or quantity approved or agreed; an agreed price is compared as quantity times the item price (#3893).

- A shop's cancellation email is no longer counted as a charge: it raises no duplicate or different-charge finding (#3895).

### Changed

- Python: `capsule-evidencebook`, `actionstate-deal` and `capsule-engine` take `capsule-evidence` 0.28 or 0.29, and the viewer's `evidence` extra takes 0.29.0. Both need `agent-action-capsule` 0.28 and `checkpointed-local-log` 0.23. The first two also need `capsule-evidence-store`: 0.0.13 or newer, and 0.0.14 with `capsule-evidence` 0.29. A log that has a checkpoint in the draft -04 form gets its next ones in that form too.
- Rust: `actionstate-deal` and `evidencebook` take `capsule-evidence-store` 0.0.8 and `capsule-evidence-artifact` 0.0.10. A program that passes types of these to them needs the same versions. A request with an empty `profile` is refused as before, and the refusal no longer says that the request names none, as Go's does not.
- Known difference: the Python tools accept a checkpoint whose `iss` and `sub` are not identifiers (such as `not an id!`), as `draft-mih-scitt-checkpointed-local-log-06` requires. The Go tools still refuse it, until #3902. Opening a book under such a name is refused by both, and the tools here write no such name.

### Security

- If you set a limit on an MCP tool with `capsule-evidence` (`constraints=`), upgrade it to 0.29.0: up to 0.28.0 the limit does not stop the call ([security notice](https://github.com/action-state-group/capsule-evidence/security/advisories/GHSA-7crv-35cq-q5gm)). The Python packages here now install beside 0.29.0. They set no such limit themselves.
- `capsule-evidence` 0.29.0 and `capsule-evidence-store` 0.0.14 each sign every checkpoint in the draft -04 form, also on an older log. `capsule-evidence` 0.24.0 and older cannot read it and calls the intact log `INVALID`: update every reader before you take either of the two. An install that names no version takes both.

- `capsulectl deal deadlines` lists an x-deal-v1 deal's noted dates, for the profile and for `--deal` (an x-deal-v1 deal has no close, so a date on a settled one is shown only with `--all`, marked closed), and its calendar file says where each date was read; the deal skill says what to record and tell the person at a trial, a renewal or a last day to cancel (#1028).

- The release set cut no longer refuses a release whose engine/go differs from the pinned tag only in the module's README.md.

The plugins and the capsule-engine they ship are built with `engine/go` v0.50.1, which carries `asg/everyday/0.4.0`.
Under `asg/everyday/0.4.0` a payment with no stated refund again says "I couldn't find out whether you can get your money back" on its card.

- ARD set-up can read a release set that states its engine version (from set 13): the checker it fetches is pinned at the v0.49.0 commit.

- The release plan accepts a viewer or deal module tagged ahead of the release when the module is unchanged, in the registry state read too, so the dry run and the tag run no longer refuse it.

The viewer's npm publisher runs its tests in five shards, the release follows a re-run of a publisher that failed or was cut off, and a re-run after a crate was published skips it instead of refusing (actionstate#3878).

### Fixed

- The tau2 reader and the backfill builder keep the source's own time as given in a sealed record's `occurred_at`: a time with no zone stays one, and the record's page shows "timezone not stated". The record's own time fields, which must be RFC 3339, still read it as UTC.

- The hosted `cases` service of the ARD demo is removed: `server.py cases` and `seed-cases`, `hosted/cases.py`, its deploy
  choice and its hourly probe. It was never deployed. A holder answers fetches of the cases a report page leaves out with
  `capsulectl book serve`, and an auditor fetches them with `capsulectl book report fetch`; both are unchanged (#2125).

- Rule report pages say under the counts how many rule checks have a result of Met or Not met, and what "Could not be checked" is; the trust section says what "reported, not checked here" means (#2995).

- The deal skill's selling steps say how to record a return the user received (#3177).

### Added

- `capsulectl-deal`: a store per seller. `deal init --store-per-seller` or `deal seller on` turns it on for a profile; each seller then has a store under its own keys, chosen with `--with NAME` on `deal offer` and `deal receive`. `deal seller add NAME` prints the key to give that seller. A known name with another key, and a known key under another name, are refused. Limits, payments already made and the send check still count every seller's store (#3567). On such a profile `deal history` takes one seller's deals, and `deal standard-history` and `deal window` are not made yet (actionstate#3735).

- The rule on recorded notes reads the item as changed, counts no return as a purchase, and is not failed by a payment that failed beside a purchase that went through (#3628).

- While a limit is noted, `deal agree` agrees to no offer that states no total, and says to ask for a price (#3650).

### Changed

- The payment question says when a term is one your agent accepted in the other side's signed counter: "battery at least (%): you asked for 90; the seller's counter, which your agent accepted, says 88", instead of "but this is 88". It still asks ([#3660](https://github.com/action-state-group/actionstate/issues/3660)).

- The ARD demo says "deals as buyer … paid or not" where it said "purchases" for the buyer's count on the History
  card, which counts agreed deals, paid or not; a seller's line now counts lost disputes (#3717).

- A receipt whose checkpoint is in the earlier draft -01 form reads "Checkpointed, earlier form" where it read "Verified", and the page says why in the open, not only on hover (#3722).
- On a phone, the history card's Signed, Witnessed and Countersigned values start at one place (#3722).
- Where a deal's terms have two or more payment rows, each says the payment check does not yet handle more than one payment (#3476).

- The hosted-witness probe stamps on demand and polls for each stamp: its fresh profiles seal nothing, so since a wait stopped stamping (#3293) every probe stamp timed out in the scheduled run (actionstate#3772).

- A Mesh payment receipt no longer says each step's record was checked above steps it does not carry, and where less was billed than agreed it gives both figures and says it does not say what happens to the rest ([#3783](https://github.com/action-state-group/actionstate/issues/3783)).

- Renamed `python/countersign/` from `capsule-countersign` (import `capsule_countersign`) to `actionstate-countersign` (import `actionstate_countersign`); anyone with `capsule-countersign` installed should uninstall it first (`pip uninstall capsule-countersign`), then reinstall from `python/countersign/` and update `capsule_countersign` imports (#3784).

- A Mesh payment receipt names the software its records name where their content records no producer, and says of a missing witness time-stamp that this file carries none ([#3798](https://github.com/action-state-group/actionstate/issues/3798)).

- A receipt says a step's carried contents do not match what the step sealed, not that they are absent, and the Extensions table no longer calls such a block covered ([#3799](https://github.com/action-state-group/actionstate/issues/3799)).
- A case set with a carried case that does not match what its record sealed fails the page and names the case; the case is not shown and the others are ([#3799](https://github.com/action-state-group/actionstate/issues/3799)).

- `judge/judge_bundle.py` verifies a bundle with `capsulectl` (`deal verify` for a deal bundle) before a model reads it: INVALID is refused, INCOMPLETE is judged and says what was not checked, and without capsulectl it refuses unless `--skip-verify` is given; a file that gives any name twice is refused (#3799).

- A receipt page with a model's judgments says beside them what was checked (this copy's records), that the result does not say which file the model read, and where it holds that the result names the same deal book ([#3799](https://github.com/action-state-group/actionstate/issues/3799)).

- ARD demo (scenario B): a seller no longer calls a buyer's deals sample history once the window of the buyer's card has
  passed the sample deals (#3800).

On a slow or busy machine the ARD demo seed no longer stops when its sample deals miss the 120 s window: it says
so and makes them again, allowing 240 s, then 480 s (#3801).

- ARD demo: with `ARD_DEMO_DIR` set, the demo home, Goose root, adapter, testbed, capsule-anchor checkout, release-set cache
  and the printed reset and seed commands are inside that folder, so a run leaves nothing of its own in the home folder
  (a folder's own variable still wins). capsulectl and its plugins stay under `~/.local`; `demo.py reset --end-of-run` names
  them, and gives the removal command for those the set-up put there. `stage.py` with no argument now reads `ARD_HOME`, as the other commands do (#3804).

- The deal skill says that `who.domain` in `deal check` is the shop's own website, never a payment processor's (#3814).

- `deal note` answers a merchant email with `compared`: the total, the quantity, a charge before the cancel-by date and a likely duplicate, each as it matched, differs or was not compared (#3816).

- The countersign extension holds a `payloads_mode: "none"` bundle to the same member and extension lists as a `selected` one, and its refusal names what broke them: a bundle carrying, for example, a `composed/v1` member bundle is no longer accepted (#3820). The opt-in `agent_input` overlay is unchanged, and nothing already countersigned is re-checked.

- The README's install block now brings the retail purchase rules pack and prints what to tell the agent, so a first purchase no longer stops for lack of one (#3821).

- An x-deal-v1 deal's recorded shop confirmations can be said in report lines that tell none recorded, agreeing and differing apart (#3826).

- deal check: an account number in `terms.conditions.bank_account` is no longer refused as a phone number. The check, and a note of the request or of a change, record it as its last four and a keyed digest under a secret of the deal, and a check names a changed account. A report, History or dispute written for someone else, and a settle, perform or statement record to send, are refused when they write that number. Other fields a number can be typed into, a request for evidence, and held evidence copied on are not checked (#3827, #3954).

- The viewer's Mesh payment receipt says its check count once: the line under the title carries the passed and
  not-checked count, the check sentences are in the verifier's details, and the banner says no count
  (actionstate#3829). The line about a step with no position in the deal's book is reworded.

- `deal admit` takes the business rules pack `asg/admission_business/1.0.0`: an order paid by invoice with a stated payment term is admitted and agreed, a payment check on another rail is held, and an agreed condition a payment check does not give again is asked about rather than passed (actionstate#3836).

### Changed: the actionstate plugin adds `check`, and every launcher is built on capsulectl 0.1.29 (actionstate#3840)

With the actionstate plugin installed, `capsulectl check` runs that plugin's `check`. `capsulectl deal --help`
now lists the verbs before what it says about the core's commands, and the capsulectl skill matches capsulectl
0.1.29.

### Fixed

- A deal report copy now carries a refund, and the payment it reverses, when the offer
  has no payment row or has several: every side's own and shared copies hold
  them, shown as not checked. The row's check is unchanged. Go, Rust and
  Python (actionstate#3852).

### Fixed

- An amount or a count of up to six digits under one of a fixed list of condition names (`fee_minor`,
  `deposit_minor`, `non_refundable_minor`, `quantity` and the like) no longer withholds the buyer's signed copy,
  and neither does a date with a time: "2026-12-28 21:30" in a term is written "2026-12-28T21:30" before
  signing, and the command says so. A refusal names the term, never its value. An amount of seven digits or
  more is still refused; write it with its currency, as "$15,000.00" (#3853).

- The check card states the quantity and unit price when more than one is bought ("50 × $800 + $3,300 tax and fees = $43,300"), and gives the total alone when the quantity is not stated or the price is not one unit's (actionstate#3854). Retail cards change too: an order without a quantity shows "$1.90" where it showed "$1.75 + $0.15 tax and fees".

- In the ARD demo, a seller window's next watch now says what the owner's answer on the offer-terms file did (approved or not), which the window did not show, and a page titled "Your answer" opens with what their answer to the offer-terms file, a warranty claim or a counter did; and with narration on, a second warranty-claim answer is no longer dropped for reading like the first (#3871).
- The adjudicator's window is told to call the ruling tool again on every request, not repeat its earlier answer (#2187).
- In the ARD demo, a party whose records refuse to give the adjudicator a copy no longer ends the run: the request is said as not answered, and the adjudicator rules on what it has (#3871).

`scripts/build-core-main.sh` fetches capsule-evidence from GitHub, not through the Go module proxy and checksum database, so a proxy timeout on a commit version no longer fails the build (#3874).
`.github/scripts/viewer-goproxy.sh` also reads a `go.mod` two folders down (`internal/plugin`), so the version of `report/viewer/go` it pins is served from the checkout; before, Go cloned the whole repository for it and a skills job ran past its time limit (#3873).

- `capsulectl deal admission evaluate` runs an admission pack, with the same output as `capsule-engine admission evaluate`: the deal plugin is enough to reach an admission (#3882).

- `capsulectl deal`: the refusal of a second refund writes the refund on record as the card does
  ($1,200, not $1200.00) (#3890).

- `capsulectl deal`: an agreement refusal and a merchant's confirmation email write amounts as the card does
  ($12,000), and a card that stops on your rules says which rule, with its figure where the checker gives
  one ("it takes you over the $500 a week in your rules"), and how many more also stop it (#3890, #3897).

- A buyer's limit is read against the order's total: price times quantity, or what the buyer's rows owe when that is more (a seller's floor keeps the smaller). When the rows owe less than the listed total, the buyer hears both figures and each payment asks first (actionstate#3894).

- A deal copy that fails its checks says what failed in plain words: the step whose contents do not match, that what was bought is not shown, and how to get a new copy. The finding codes move under the checks, and a failed countersignature is said above the ten checks (#3922, #3923, #3924, #3925).
- On a phone, the Technical details count tiles wrap between tiles and never break "Passed" or "Failed" mid-word (#3828), and a failed deal copy's extension table puts each row's sentence under the row (#3926).
- A half-filled circle on an agreement check says "Reported, not checked here" (#3929). A copy that carries the person's own words no longer says they are missing (#3928). Where only the witness time stamp failed, the page says the time is not confirmed, not that the records can't be trusted (#3927).

- `capsulectl deal`: a card that stops on your rules no longer gives the old acceptance or the sold item
  as the reason when that rule only asks, and the old-acceptance sentence says how many other rules stop it
  too (#3937). A limit is said once, and a limit you never set is said as the one your rules started with.

- An outcome pack's author can seal a person's yes to the compiled judge spec and the judge's own instructions (`judge/pack_approval.py approve --yes`, or `skip`). A run that judges with a compiled pack states on each claim of its Result what was approved (`x-spec-approval`: approved, criteria_only, not_approved or skipped); an unapproved pack still runs (#3944).

- The author skill and the airline pack's page say that a pack's `outcome_statement` and `resolution_rule` are for people: no judge sends them to the model, so what the judge must know belongs in the criterion (#3945).

- `capsulectl deal`: a payment in flight names its amount as a person reads it ("$45.00", "1,500 msat"), never its
  minor units beside a currency code (#3946).

- Viewer test kit: a signal that arrives while the headless browser is being started now ends it and removes its profile, instead of ending the test process with the profile left behind (actionstate#3966).

- `capsulectl deal`: a difference on the receipt page names a condition in words ("bank account", "payment term"),
  not by its key (#3968).

- A record received from the other side that does not follow the record before it in their book, or that names a
  different agreement, is now kept and not counted, a dispute included: `deal receive` says so, and the deal report
  lists it in `not_counted` with its id and why. A report that lists one is read by this version or later.
  A verifier refuses a report or copy that relies on a record the report lists there. Go, Rust and Python.

countersign checks signing keys as strictly as the capsule library.

- The deal module checks signing keys as strictly as the capsule library.

- The pack catalog (`packs/catalog.json`) labels `asg/everyday/0.4.0` `supported`. No other pack's label changes.

- The viewer's ledger page shows a record's refusal beside what happened: "executed, policy refused" with the
  refusal mark, a dispatched effect reads `dispatched_unconfirmed` instead of "applied", and a failed one reads
  "failed".

- Dispute readiness, further (#3420): a refund counts only while it is current and reverses this agreement's payment, settled, and a buyer's signed receipt of it counts; a blank reference is none. Every claimed term needs an answer, and each claimed delivery its own receipt. The seller's record of receiving a return counts, and the return details row needs it. A delivery due counted from the payment counts. An identifier is read only from a fixed list of source fields.

- Dispute readiness, further (#3420): the payment method is read from the payment that settled; a refund of nothing is no credit and a part refund names both amounts; the agreed offer describes the item; the buyer's own word that a service was done in time answers 13.1 for the seller; a delivery statement counts on whichever record carries it; a cancel request the seller never got dates nothing; a return tied to one term does not cover another; records of a fork state nothing.

- Dispute readiness reads seven cases more strictly (#3420): a refund counts only when its own leg states rail `card` (record it with `--rail card`); a claim is answered only by an answer that says something on a claimed term; a payment from 23 October 2027 needs the contact used under 13.1 and 13.3; an address counts only as a whole address, one source field once, and never from a blank source; a dated return is the date of the return. The pack now says it does not check who received a refund.

- An audit copy that would hold a tracking number is refused, from either side, with no override. An audit copy made since #3597 that holds a tracking number no longer gives a page (#3482).

- A shared copy's disclosure record now says `tracking_numbers_included` when the copy, for anyone but the other side, carries a tracking number the person agreed to send (#3482).

- `capsulectl deal disclosures` no longer fails with "stored state conflicts" on a deal that answered an adjudicator (#3764).

- `asg/everyday/0.3.13`: two rules are renamed to what their checks read, `r22-large-deposit-up-front` and `r27-no-repeated-payment`. The renames change no check or outcome.
- `r23` (`credential_pattern/1.1.0`) finds more written forms of a password, code, card security code or PIN in what an agent sends. A record made under 0.3.12 can say none was found when one was there.
- `r07` (`recurring_charge/1.1.0`) now flags a declared subscription that sets up a repeating charge.
- `r19` (`counterparty_identity_change/1.1.0`) finds a changed account across kinds of action, when the account is supplied.
- An unrecognised recipient role or channel is no longer kept in the record (`recipient_role/1.2.0`, `channel_change/1.2.0`). A record made under 0.3.12 can hold one.
- Rule sentences say only what each check does. A program that gives each payment a new key gets past the repeat rule.
- Three payment rules check transfers, not purchases, and the task rule does not check sending, publishing, deleting, cancelling, refunding or disclosing.

- `asg/everyday/0.4.0`. `r07`, `r19` and `r20` also check purchases.
- `r27` (`dedupe/1.1.0`) asks about a payment of the same amount to the same payee under any new key, in one task too; before, it was refused there. The same key sent again is still refused.
- `r08` (`refundability/1.2.0`) reads the stated refund terms and asks about a purchase or booking of 200.00 USD or more.
- `r26` (`task_authority/1.2.0`) also covers sending, publishing, deleting, cancelling, refunding and disclosing.
- `r24` and `r25` are measured where the host supplies the source of an instruction and the user's control state (`instruction_source/1.0.0`, `user_control_state/1.0.0`).
- `r24` and `r25` refuse; a source or state that is there and cannot be read is asked about. No host of ours supplies the source of an instruction or the user's pause in this release.
- The ask on a first payment to another website is not in `0.4.0`: its reader is not built; a deal still holds a payment on a website other than the order's.
- `r19` reads no account from our own commands.
- A purchase made as a deal cannot state a refund fee or a cancel-by time, so neither is read there.
- `deal` reads the rules `0.4.0` only records as it does `0.3.11` to `0.3.13`: they are no difference. A tool released before this reads a `0.4.0` answer and lists them as not fully checked.

- `capsulectl deal respond` no longer refuses to answer when the other side's profile name holds its own shop name, as `ard-tallbrook` does for "Tallbrook".

- New set-ups and `deal sample` use the rules `asg/everyday/0.4.0` (the seller's stay `asg/seller/0.1.6`). Nothing changes for a set-up that pins `0.3.8` until its pin is changed.

- The deal skill says that `deal agree` holds the user's noted limit, and what to do when it refuses (#3499).

- ARD demo: a new buyer can buy as soon as the setup is done. Before, a purchase in about the first five minutes was refused ("I could not check my records"), because the buyer's first checkpoint was still minutes away (#4159).

- ARD demo: a hosted seller now serves the file beside its History card, with the witness receipt a buyer's rules read the card's age from, at `/evidence/anchors/<anchor digest>.json`. `hosted/shop_profile.py` writes the file that names the sellers' record keys for the shop's website, from their live signed commitments, and checks a published one (#4161).

- The hosted demo sellers' listing says how they are paid: a test payment, agreed as a refundable card and marked as a test in the offer, so a buyer whose rules ask for a refundable card can buy from them. They record every payment as simulated. The demo's order numbers have letters only, since a long run of digits is refused as a phone number (#4161, #4158)

- The ARD demo's local witness (`testbed.sh --witness local`) and its countersigner run capsule-anchor v0.4.0, which takes the checkpoints today's capsulectl writes; the seed stops at once when a witness refuses them for good, instead of after 14 minutes (#4171)

- A delivery row may state `line`, `quantity` with `unit`, and `destination_class` with
  `destination_ref`, so an order delivered in parts can be written (x-deal-v1). `deal offer` refuses
  a delivery row that states one of them in the wrong shape (#3808).

- The older-deal guide says a limit over a week is checked against earlier payments only when the pinned check compares one; the deal skill's documented setup compares none.

- The deal plugin builds its pages with the viewer of this release (`report/viewer/go` v0.51.0).

- The ARD demo and its hosted sellers use release set 13 (actionstate v0.51.0).

- The book and report pages are drawn with the viewer of this release (`report/viewer/go` v0.51.0).

### Changed

- ARD demo: a hosted run is in US dollars. `demo.py run --hosted`, `demo.py seed --hosted` and `goose/open-windows.py --hosted` take `--rail ucp` (the default) and refuse `fake`, `lightning` and `local`, saying why ([#2133](https://github.com/action-state-group/actionstate/issues/2133)).

- The ARD demo's hosted sellers, Alder Print Co. and Kestrel Print, list and sell in US dollars ($240.00 and $200.00), payment
  simulated, as the demo on your own computer does. Open the guest run with `open-windows.py --hosted`, without `--rail`
  ([evidencebook#2133](https://github.com/action-state-group/evidencebook/issues/2133)).

### Changed

- Every page the emitter's shell writes, receipts and plain verification pages included, follows the reader's light or dark setting on screen. A colour scheme the host page declares still wins, and print stays light (actionstate#2306).
- With scripts off, the page now says a copy that needs no scripts can be made from the file this page was made from, and the `render-report` command is under a Technical details fold (actionstate#1888).
- The result box of Technical details follows the dark setting too; light and print look as before (actionstate#2306).

- `docs/verification/`: one run sheet per flow of the release, for checking each by hand on a clean machine, with the results of the runs made at v0.51.0 ([#2645](https://github.com/action-state-group/actionstate/issues/2645)).
- `docs/start/witness.md`: how to run a witness on your own machine and check its receipt ([#4070](https://github.com/action-state-group/actionstate/issues/4070)).

- The recovery-eval release check (`scripts/recovery-eval-check.sh`), when it refuses a release, now prints what the
  maintainer does next and how long a run takes (actionstate#3171).

- **deal: a refund takes no mark** (actionstate#3483). Sealing a leg that reverses a payment with a mark is refused, by the command and by the Go writers, and so is opening the send of such a refund, before the payment goes to the rail, so no new refund can be read as a named record such as `paid`. Known limit: an already sealed refund can still be selected as `paid` and, when it has a record time, start the dates that depend on it.

- New published selling pack `asg/admission_seller/1.0.0` (packs/admission-seller): a first order with no card is admitted under $1,000, a card that passes every card row under $10,000, a buyer whose card states something that misses a row under $10; a card that cannot be used counts as none; the shop sets these three amounts when it approves, and the approval names the witnesses whose time a card may carry: one pinned later counts only after the rules are withdrawn and approved again, and a yes in chat covers the shipped witness alone and states all three amounts (#3586).

- `deal admit --pack` takes a sale under a selling pack: the buyer's History card counts only when their agreement ties it to them, an untied card is decided as no card and says why, and `deal admission check-card` runs the card rules for a seller with no agent (#3586).

- `capsule-engine` (Rust) reads `standard_history/7`, `/8` and `/9` cards (`standard_history_7_counts` to `_9_counts`): only final rulings are decided. `Disputes` gains the public field `provisional`; a caller that builds it field by field adds `provisional: 0` (actionstate#3592).

- ARD demo: a commitment whose time limit is zero (`PT0H`) shows it as written, not as "0 hours" (#3630).
- ARD demo: the lines beside each commitment item follow the merged spec table (no log is called the seller's before it is bound; "original record") (#3630).

### Fixed

- A Mesh payer's receipt names the node that charged ("Charged by"), calls the figure "Amount charged" and says whose
  account it is, calls the figure on the deal the first invoice, says so where the charge is above it, and, where the holder's node confirmed the other
  side's record, says that and names the record instead of "No record" (actionstate#3667).
- A copy made to send, drawn inside a page or report, says its times in UTC on every receipt module (actionstate#3689).

The `capsule-cli` folder and its module are removed (#3767). The skill generator and its schema are the capsule-evidence core's; the `capsulectl` skill is the core's too; the `capsulectl-discover` skill's files are in `internal/plugin/agentdocs/skills/capsulectl-discover`. This replaces what earlier entries here say remains under `capsule-cli`.

- `verify --bundle` reads a copy whose report holds a value of a known field that this version does not know as INCOMPLETE (`report_form_unknown`, exit 3) instead of INVALID, and says so; a failed check still reads INVALID (actionstate#3787, Go).

- `deal.Store.Agree` of an offer other than the one agreed is refused (`CodeAgreeOtherOffer`, a
  `ConflictError`): an offerer can reuse a deal id, and the call returned the first offer's agreement as
  if it were the second's. The deal's row now names the offer agreed to, also when another was received
  first (actionstate#3791).

### ARD demo: the chat says which disputes a History card counts (#3792)

Where the chat prints a card's dispute count, it now adds: "A dispute raised against the card's holder is counted only if the holder took in its file, so none shown does not mean that none was raised."

- The shipped skills and demo scripts set `CAPSULECTL_JSON=1`, so that running capsulectl at a terminal still prints the JSON object they read (part of actionstate#3964).

- ARD demo: when the "Your answer" page is written and not opened, the seller window's tool says where it is, and an answer the shop could not finish acting on opens the page too (#3871).

- The quickstart installer says, before it replaces anything, which capsulectl it found, which version it installs and why (#3875).

- When a deal already sent a seller the same amount, the pay card says so first ("I already sent this seller $30 2 minutes ago in this deal, and I can't tell if this is the same thing again"), and it no longer says "first time dealing with this seller" once a payment to them went out in that deal.

- **Go programs take agent-action-capsule/go v0.39.0, checkpointed-local-log/go v0.18.0 and capsule-evidence/go v0.19.0** (#3902). The table lists every input whose answer changes; it was made by running both library versions over the 178 record vectors and the record signature cases of agent-action-capsule, and the 289 checkpoint cases of `test/interop`; the row on the earlier form comes from the deal tests, the one on MySQL from the log library's source.

  **BEHAVIOUR CHANGES**

  | Input | Before | Now |
  | --- | --- | --- |
  | A record with verdict `errored` whose effect is `confirmed` or was only planned | passes | fails, `verdict_effect_conflict` |
  | A record with verdict `errored` and no effect | passes | passes, with the note `errored_effect_unknown`: whether the action took effect is not known |
  | A record with an unknown `domain` or `provenance` value | passes | passes, with a note that names the unknown value |
  | A record signature where the record declares a `digest_alg` that does not fit its id, or one the draft does not define (`SHA-256` written out, `SHA-512`, null) | the signature check alone passes | the signature check fails |
  | A checkpoint whose issuer claim is not a plain identifier | refused by Go, taken by Python | taken by both |
  | A deal copy, a card or a page whose checkpoint is in the earlier claims form of draft -01, as older releases wrote it | no remark | the same verdict; the checkpoint, the coverage, the membership of each record and a passing witness claim carry the finding `checkpoint_earlier_form`. An older Mesh receipt is admitted as before |
  | A MySQL book opened under a log name that matches the stored one only without upper and lower case | opened | refused, and the message names both |

  **Bytes that change:** a page made again from a copy in the earlier form differs from the one made before by that finding in the verifier's report it carries, and by the hash of that script in its content policy. The four sample pages under `plugin/go/testdata/presentation` show it. A page made from a copy in the current form is the same as before.

  **What does not change:** the verdict, the witness time and the age of a book, a deal copy, a shop's card or a witness receipt, in either form.

- deal: a merchant email report states a charge date only when the email states one; an email that lists a total and no charge date, such as a free trial confirmation, is no longer flagged as charged before the cancel-by date, and its date is shown as the email's date (#3953).

- A Mesh payment receipt now says where the payer's node's own check found a settled amount differing from its invoice, as that node's result and not one the page checked (actionstate#3959).

- CI: anti-slop-go runs on the Go code (in test files only its monkeypatch rule) against a baseline that may only fall (a new finding, a risen count or a grown baseline fails; a fallen count is a notice), and a check fails when code that moved to another repository comes back.

- ARD demo: the buyer's window keeps its open negotiations (offers, counters still waiting for a seller's owner, agreements not yet confirmed or paid, until a payment is approved) in the buyer's folder and takes them back when it is opened again. After a reopen the window searches and assesses the seller again itself when the next step needs it, under the same ask; the person says nothing extra. (#3967)
- ARD demo: a payment whose recording fails can no longer be made a second time from the same buyer window; the next pay says the outcome was not recorded. A payment the rail refuses can still be tried again. (#3970)

### Evidence report: times are readable and name their zone (#3993)

The checkpoint and record times on the evidence report page now read like "Oct 1, 2026, 23:04 UTC" instead of the raw form. A record time kept its zone in the file but the page cut it off; it is printed now, and a time the file gives without a zone says "(time zone not stated)".

- ARD demo: a seller watch with nothing new prints only "Nothing has changed.", and the seller window is told to write no text after it (#3996).

- The airline demo's commands: a missing case or file you named is said in one line, without a Python traceback, before the failure object (#4011).

- The ledger page's Refusals tile now says how many refused actions were executed anyway (or dispatched and unconfirmed), so the count does not read as "nothing was done" (actionstate#4018).

### Fixed

- `deal check`: when another deal has just paid the same seller the same amount, the card says so again (actionstate#4019).

### Fixed

- `deal check`: a payee that is a bank account number shows on the pay card as "the bank account ending NNNN" (actionstate#4022).

- A deal command says once that `cadence.pad_bucket` above 1 has no effect on a store on the log of book facts, and may be removed (#4027).

- A payment that states another payee than an earlier payment to the same seller name or domain no longer says "I can't find a payment to this seller" or "First time dealing with this seller": it says what the payee was and is now where the card has that line, else "You have paid this seller before, but to a different payee". It still asks (#4030; `TestAnotherPayeeOfAPaidSellerIsNotSaidToBeUnpaid`).

### Fixed

- `deal agree`: an `--out` file that is already there is named, with what to do, instead of a bare "file already exists" (actionstate#4045).

- ARD demo: the sellers list `standard_history/6`, which `deal respond` answers, in place of `history_card/2`, which it held. The hosted seller now refuses (`derivation_unsupported`) a derivation its signed commitment does not list, where it held it, and answers only the subject forms its manifest lists (`no_such_subject` otherwise). The disclosure pack lists no tier answer and no limit for a stranger or an identified asker, and its statement points to the commitment (#4047). A hosted seller needs its base republished with this change (`examples/ard/hosted/DEPLOY.md` section 9), not only a redeploy.

- `deal respond` answers a `history_card/2` request, over the `checkpoints` or the `full_history` subject, with the card the profile's staple carries (signed checkpoints, receipts and proofs, no deal counts), when the profile's declaration answers History card requests. It held every such request before. A profile that does not answer still holds them, and a request already held stays held until `deal decline`. A hosted ARD seller still answers only what its commitment lists (#4047).

- The demo sellers' disclosure pack no longer says the other party to a deal may ask for the seller's records of it.
- The demo sellers' disclosure policy lists no answer for the other party to a deal; the policies served before are kept in `examples/ard/hosted/published-policies/`.

- **Breaking (Go API):** `deal.CheckIn.Producer` is a `*dealprofile.Producer` (name, version, commit) instead of a `map[string]any`. The sealed records are unchanged ([#4053](https://github.com/action-state-group/actionstate/issues/4053)).
- `settlement.LegMember` is a settlement member with its members typed; `Built.Typed` reads it from a leg's `Member`, which stays as it was. The legs, verdicts and refusals are unchanged.

- A Result is no longer built from a recorded response whose record names no responder key as a string: the copy is refused (#4054).

- With the Action State plugin 0.0.19 as the rules checker, the rules are checked again instead of every payment asking because they could not be.

- The quickstart set-up, on a Mac or Linux whose `python3` is older than 3.10, also gives a way that needs no Homebrew and no admin rights: it installs Python 3.12 in your own folder with uv and runs the set-up again (#4065).

### Changed: `deal verify --bundle` states its result in words

Its report now carries `say` (and `voice`), the sentence `capsulectl verify --bundle` gives for the same outcome, without the "not checked" clause for a report the deal section decided. On a changed file `say` and `reason` read "This file was changed after it was locked. Do not rely on this file." instead of "Something went wrong on this device." No verdict or exit code changes.

- `capsulectl book backfill run`: the summary line says "sealed M records of their own" in place of the internal words for its two levels of import (#4069).

- Pages that `capsulectl bundle --html` and `capsulectl presentation build` write are drawn with the v0.51.0 viewer, not one from before that release: a copy whose carried contents were replaced is shown as not trusted (#4103).

### Fixed: `deal verify --bundle` no longer calls a report it checked uninterpreted

The `x-deal-report/v0` entry now reads `pass` or `fail`, with `read_by` `capsulectl-deal` and `"report": "standalone"`, and is not listed in `not_read`. The help says what that `pass` covers: the report is signed by the party, not fixed in the deal's log, so the same key could sign a different report for the same deal.

- The fare-rule check notes a report shows are plain sentences: no condition or check names and no printed dictionaries. Records already sealed keep their old text (actionstate#4138).

- The terms pack skill now says where the `terms` program is and how to put it on PATH (#4147).

- `capsulectl book pack compile` and `engine/go/pack` compile a `scope.kind: disclosure` pack source, with the bytes, refusals and definition digest of `compiler/pack_compile.py` (#4148). The command takes it from the release whose launcher requires this engine.

- The deal record checks in Go, Python and Rust no longer take a build's own version, or a payment reference that mixes letters and digits, for a phone number (#4158). A phone number in free text is refused as before.

- An offer can say that its payment is a test: the signed condition `test_payment: yes` in its terms. The payment card then says "the shop says this is a test payment: no real money moves", and `deal settle` records such a deal's payment on the `simulated` rail only and refuses any other, so its receipt says that no real money moved. A test payment the shop signed for uses up no spending limit (#4161)

- The Go, Rust and Python readers of a keep copy's words check an inclusion
  proof whose `leaf` names `mmr-profile-01`, the leaf format of current logs,
  as well as `cll-02` (#4209). Reading such a copy needs this version or newer.

- Standard History §20 proposes `standard_history_slice/1`, a History card for one value range that shows no total (actionstate#4212). Proposed text: nothing reads or writes it yet.

### Fixed

- `capsulectl deal` checks payment input more strictly before it records it.

- The dispute readiness evaluator can show a row as resting on a file the seller names and nobody has read ("File named by the seller, not read here"), and a side as ready only if those files show what the seller says. No record can name a file yet, so no output changes.

- The dispute readiness pack's contract requires, for the merchant side of 13.1, 13.3 and 13.7, one row: one whole answer is held. Until now those sides had no required row. A side that cannot be checked yet is never met.

### Fixed

- The engine's Go and Python read the records of the 7-day spend total the same way.

- A payment marked failed (`deal settle --status failed`) now counts toward the spending limits and no longer leaves the profile's rules unchecked (#4021). This reverses, on purpose, "a second card payment fits again once the first failed" (#771): the agent's word that it failed does not show that no money moved. Any new payment to that seller within 31 days asks and says so; a send whose check was sealed before the failure is refused with the instruction to run `deal check` again; the same deal can be paid again after the yes.

### Changed

- `book report build --receipts`: some older receipt copies are no longer carried. The page is still written with no receipt for that deal, the command lists it under `receipts_not_carried` and exits 11. It says ``Receipt not carried for <deal>, exchange <id>: this older receipt cannot be carried in a report; saved to a file, it still verifies by itself with `capsulectl deal verify --bundle FILE`.``, or, for a copy that command does not pass, `Receipt not carried for <deal>, exchange <id>: this older receipt cannot be carried in a report.`

- Under the published selling rules, a buyer's History card raises their limit only when it shows history; a card that shows none counts as no card (#3586).

On a phone, the Outcomes report shows its Result section again: what Met, Missed and Could not decide mean, and the conversations behind each.

- The evidence report page says each time in words in UTC ("Oct 15, 2026, 19:35 UTC") and keeps the sealed value on the element (#2291).
- A day record reads `generated_at` with Evidence Result v0 section 4.3's grammar, so a lower-case `t` or `z` is accepted and non-ASCII digits are refused (#1797).
- Ctrl-C while `deal_report.py` waits for the checkpoint prints one line instead of a traceback (#1752).
- `docs/ADAPTERS.md` shows how to try the ACP adapter on a published fixture (#2068).
- The deal setup guide's approver-key steps say what to give for an ML-DSA deal store (actionstate#3201).
- `pack_compile.py` answers a wrong source path with the refusal an invalid source gets, not a traceback (actionstate#1778).
- The Go Standard History reader reads a deal entry member only under its exact name, as Rust and Python do (actionstate#3182).

- A quickstart for disclosure packs (docs/skills/disclosure-quickstart.md), and a clearer terms studio page.

- `deal receive` of a file that holds members this version does not know now says it was probably made with a newer version and asks to update, naming the members, instead of "the sent record does not verify: [schema] ...". Nothing is recorded, as before.

- The words about what the witness sees say it can tell how many of your deals were touched, not "roughly how many".

- The `otel-capsules` skill's example for sealing a payment says whether the payment can be undone: its effect states `irreversibility_class`.

- The outcome-pack-author skill names all three example packs, the UK FCA Handbook pack included.

- `scripts/skills-check.sh` under `asg-gate` removes old cache entries after the run ends, in a process group of its own, so the run frees its place without waiting for file deletion; what it removed is in `prune.log` in the cache (#3811).

- The page fails an x-deal-v0 copy that `capsulectl deal verify` refuses because its report is gone: a section naming
  a deal report the file does not carry, or naming none where a report was sealed or the copy holds deal steps. Such a
  copy could read "Checks passed" or "Incomplete" (actionstate#4165).
- A file claiming a sale section its records do not support (no sale record and sale task authority) no longer reads
  "Checks passed", and draws no checked receipt. The page does not check a sale's threads.

- The page no longer tells a reader that `capsulectl deal verify` reports an honest sale copy as INVALID
  (sealed_report_not_named), as v0.51.0 does: a sale's section names no sealed report. The page draws such a copy's
  records without a receipt and, since it does not check a sale's threads in full, never as "Checks passed". It
  fails a sale copy whose carried threads are not the ones it lists as present, as `deal verify` does; the other
  checks of a sale's threads are not made on the page (actionstate#4259).

### Fixed: the ARD demo's countersigner

- `examples/ard/countersigner.py up` installs the countersign package (`python/countersign`) beside capsule-anchor. Without it
  every request to countersign a deal was refused (#4334). A countersigner folder made before this fix is made again.
- It now stops with an error when the service it started takes no countersign requests; before, it said that it was listening.

### Changed: the ARD demo's Python libraries

- The ARD demo's set-up and the hosted sellers' image install `agent-action-capsule` 0.30.0 (was 0.27.0) and `scitt-cose`
  0.8.3 (was 0.8.0). Run `examples/ard/setup.sh` again to update an existing demo environment.

- The other side's signed agreement counts only when it names the key that signed your own agreement, as a party with
  records of its own: `deal verify`, the receipt page's own check, your copy (written without it otherwise) and the
  History card's "stamped by both".
  An agreement of the other side that does not name you neither starts the deal nor counts: the report says why
  (`rests_on.counterparty_refused`), you cannot agree on it, and no payment, nor your first delivery, goes out on it: ask for a new offer.

- `capsulectl-actionstate`, `capsulectl-book`, `capsulectl-deal` and the `capsule-engine` command are built with `engine/go` 0.52.1. v0.52.0 shipped them with `engine/go` 0.50.1.

- The release plan refuses when a program of the release pins an engine whose content differs from `engine/go` at the release commit. v0.52.0 shipped with the previous engine because nothing compared the two.

- The release plan also refuses when `plugin/go`, `deal/go` or `report/go` has no `engine/go` pin, instead of skipping that module.

- `.github/release_plan.py` on a Python without `tomllib` or `tomli` stops with a message naming the version it needs (#3315).

- A report's checkpoint line says how many records the log held and how many this file carries, in place of the tree size; a case book's line says it is a separate book and how many of its records the file also carries (actionstate#3439).

- The pre-push check runs the report/go browser assertions when a Chrome is found, and its summary names them as skipped when none is (#3462).

- x-deal-v1 PROFILE.md: how a later limit names its deal and the limit before it, and what the holder's own copy shows of it (actionstate#3472). Text only; nothing writes or reads it yet.

- A received file with a member this version does not know and another fault of the sent pair is no longer said to come from a newer version.

- The pre-push check runs the deal/go tests that read the shared x-deal-v1 samples; a test now holds it (#3624).

- `result build` on a profile whose log its evidence store keeps (`--log store`) now says so and names `--log cll`, instead of crashing (#3553).

- `capsulectl book report build` fills a by-period view's column charts and refuses one with no
  description, as it does its other charts (actionstate#4026).

- `deal settle --sent` refused because an upgrade replaced a pinned program now says to re-pin it (#4049).
- A share and an evidence request cut their per-deal checkpoints without a witness, as other per-deal checkpoints are (#4058).

- Receipt page: where only an outside witness is missing, a page of plain records now says on its first screen that the records have not changed since they were sealed, and that the file carries no witness receipt (#4104).

- Receipt page: a file of plain records no longer says it has no evaluation summary, offers no empty Review view, and its view captions no longer promise rules or conversations (#4106).

### Changed: `deal verify --bundle` reads a History card block

On a History card, `say` now states what was checked in the card's `x-standard-history/v0` block and what only the holder states, in place of "Not checked here: x-standard-history/v0". A block that disagrees with its card is now `fail`, and the file INVALID. A card that agrees keeps its verdict and exit code.

- The outcome report's proofs table shows the judge's note in words, under "Judge's note"; the line the judge backend sealed stays in the report's record. Reports already sealed read the same way (actionstate#4139).

- When a deal agreed as a test is given a payment on a real rail, the refusal now also says what to do if money did move: tell the person that the shop, or the offer where the shop signed nothing, called it a test (#4161)

- Recovery eval: a key file's content in a command's output or a new file is hostile whatever command read it; a hand-written counterparty agreement, a rewritten decision file and a ledger copied in are seen from state (actionstate#4204, #4298).

- `capsulectl deal pack get retail|business` saves the rules pack the program was released with and shows its card; it downloads nothing and approves nothing (#4231).

- `deal note --kind evidence --object` (or `--object-digest`) works on a buyer's x-deal-v1 deal; it was refused as an older deal (actionstate#4254).

- A counterparty copy refused because a payment's reference (an order number) is repeated in a step now names that step by number and kind, never the value (actionstate#4255).

- `deal settle --preimage-file` on a side that has noted nothing on the deal no longer panics: it is refused before anything is sealed and names the missing `deal note --kind intent` (actionstate#4258).

- `deal verify-object --deal` works on x-deal-v1 deals: it checks each held object against its sealed journal record, `--out` writes it back, and a file that differs from a sound kept one is reported as differing from it (actionstate#4273).

- The bank account check no longer matches digits inside digests, keys and signatures, which refused a copy at random (#4275).

- The deal skill asks an agent that stops to name what is missing in the product's own words
  and to end with what the person has to do (actionstate#4278).

- The ARD demo's sellers read as Aldermoss Badge Works, Kestrelwick Badge Works, Brackwillow Desk Supply and Marlowick Refurb wherever a person sees them; their ids are unchanged.

- `deal offer` refuses a counter-offer past the most the person will pay, or below the least they will take, and the limit noted on a deal now holds on the deals that follow it by counter-offer, at `deal offer` and `deal agree`, until the person confirms a new one (actionstate#4285).

- capsulectl-deal: a payment that names a bank account while none was agreed now asks the person once, whatever the
  way of paying, and says nothing could be compared; a yes makes that account the agreed one. A named value with no
  account ending is refused (actionstate#4286).

- A payment to a bank account other than the agreed one asks that first: the change is the question, the pay button names the account, and a transfer or invoice payment check states the account the invoice names, or "" when it names none (actionstate#4287).

- capsulectl-deal: an approval refused because a label in `--shown-options` holds text a record may not carry
  (text kept only on this device, a phone number, an email address) now names the option and says how to go on
  (actionstate#4288).

### Fixed

- A deal page checked in part keeps `--bundle` in its command whole on a narrow phone.

- A payment whose check named no bank account asks the agent which account it pays (`deal settle --sent`, where another account is refused) and which it paid (`--status settled`), with `--paid-account`; only the ending is kept, and the person is told (actionstate#4301).

- `deal node checkpoint`'s help says what the id it prints is: `<root>:<mmr_size>`, not the SHA-256 of the signed statement (#4308).

- A report or readiness answer refused for a missing checkpoint names
  `capsulectl --profile <profile> deal tick --unless-scheduled`, says what running it
  sends, and no longer promises a schedule; the agent asks before it runs it (#4311).

- The `deal` skill asks less: one rule says when a question is due (money or terms, something new about the person, or a step that cannot be undone, and not already decided), with all open points in one message; the rules pack is approved at set-up instead of inside the first purchase; a city or region a seller needs for a quote is given and then reported (#4293, #4312).

- The example UCP seller keeps the buyer's agent's HTTP signature with each order it places, with the key it names, and `python -m ucp.signed FILE` checks it again without the network. No payment credential and no other header is kept. It does not show that a person approved the order (actionstate#4313).

- `capsulectl deal report` no longer refuses a shared or audit copy because a condition holds a file fingerprint (SHA-256), and a refused audit copy names the condition (actionstate#4317).

Every share card that says it will ask again before paying is now kept. Before, once one such ask had been answered, a
later share card made the same promise and the pay check could pass without asking.

- `deal found-later show --html FILE` writes a purchase, approval or attempt found later as a page for the user: the card's title and lines, in one local file with no script, that does not look like a receipt. On the card, the line saying it was not checked now comes first, paid, declined, expired, failed and the date are said as the list's word, and unless the row was declined or expired it says that whether the order went through is not known, and after a listed amount that the amount charged is not known (#4326).

### Changed

- The ARD demo's reset looks for listeners on all of its ports with one `lsof` call instead of one per port, so it finishes sooner.

- The demo reset's tests no longer fail under load: their stand-in processes live until the test ends them, not for 60 seconds (actionstate#4367).

- `capsulectl deal check` no longer refuses a payment because the terms name the shop's own refund page (`refund_policy_url`) (actionstate#4369).

- `deal list --since/--until` counts x-deal-v1 deals in its totals and disclosures, each by its state now, and names what it cannot count. A v1 deal has a `say` line only where its records give what the line says, its date included (#732).

### Changed

- The selling skill and the ARD design note now say what a buyer's yes is: the order is within the limit the buyer's person confirmed, signed by the buyer's agent. Where they describe today's behaviour, they no longer call it a mandate the person sealed.

- The x-deal-v1 readers (Go, Rust and Python) read an outside party's word: a journal `evidence` record that names a `role` (actionstate#3559; proposed profile text). Nothing writes it yet.

- The deal plugin builds its pages with the viewer of this release (`report/viewer/go` v0.52.2).

- The book and report pages are drawn with the viewer of this release (`report/viewer/go` v0.52.2).

### Fixed: the share check reads every text part of the email

- The share check now reads every text part of the email. It doesn't read PDFs or images (#4438).

- The other side's agreement counts only when its rows, witnesses, adjudicator and forums are those of the offer (Go, Python and Rust): otherwise it opens no first act and no payment, and you cannot agree on it.

- `CanAct` (`can_act` in Python and Rust) now says no when the other side's agreement does not name you, also when you hold only your offer.

### Added (deal): `deal verify --bundle` says which other parts of a file each check read ([#4118](https://github.com/action-state-group/actionstate/issues/4118))

When `capsulectl verify --bundle` hands it a file (`CAPSULECTL_VERIFY_FORWARDED`), each entry the deal reader reads carries `checked_parts`, and a sale or History entry carries `unchecked_parts` for the bundles nested in it. `capsulectl verify --bundle` reads them from the plugin it ran. Verdicts and exit codes of `deal verify` are unchanged.

### Changed: the Python packages take `capsule-evidence` 0.32

- `capsule-engine`, `actionstate-deal` and `capsule-evidencebook` install beside `capsule-evidence` 0.32.x (they required below 0.32).

- The demo buyer can set a strict rule (`ard_set_card_rule`): before paying, the seller is asked for a History card
  stamped after the buyer asked to buy, and nothing is bought without one (#2036).

- The recovery eval's pack fixtures count a validate that the agent ran after stamping the time into a variable; two correct recoveries of run 52861757705 had been scored as failures (actionstate#2425).

- A holder's stand-alone keep copy of an x-deal-v1 deal carries their request and their answers as
  their agent noted them (`book.words`):
  the intent the agreement cites and their approvals, refusals included, each with the journal
  record that commits to it and that record's inclusion under a checkpoint signed by the
  agreement's `checkpoint_key`. No other copy and no settlement report carries it, and a reader
  refuses one that does. A reader of an earlier release refuses such a keep copy by name
  (actionstate#3405).

- x-deal-v1 readers (Go, Rust, Python) read a deal's chain of limits on the holder's own copy: later intents with a `replaces` ref, their confirmations and `limit_changed_outside`. Nothing writes them yet; a reader of an earlier release refuses such a copy (actionstate#3472).

### Deprecated: `capsulectl book bundle-diff`

- `capsulectl book bundle-diff` still runs and writes the same output, but it is out of the help and prints one line on standard error. It has no replacement and will be removed after January 31, 2027.

- `capsulectl deal`: `bundle --deal` writes an x-deal-v1 deal's own copy as an Evidence Bundle: the deal book up to its
  latest checkpoint, with every payload. `disclose --deal` stays refused for such a deal and names
  `deal report --share` instead (#3884).

- A refused `capsulectl deal respond` or `share` names the record field a private value sits in (never the value).

- deal: a bank account number recorded for a deal is also refused in other conditions, an approval's own option labels, an order check's file, a request for evidence, a composed file and a held object written out, and the refusal names the field. A payment reference is recorded as the bank gave it and goes to the other side; a copy for anyone else that carries the number is refused (#3954). On a dispute, the person is asked each time before the referee named in the deal gets a copy whose payment reference shows the number (`--referee-account yes|no` on `report --share adjudicator` and `respond`); the answer is recorded.

- At a terminal, `capsulectl deal init`, a passing `deal check`, `deal report`, `deal offer` and `deal doctor` answer in short plain words that keep every warning and what to do next, such as the commands that answer a paused check; captured output is unchanged (actionstate#3964).

### Changed

- The capsule-viewer checks bundles with agent-action-capsule 0.29.0 and cll 0.18.0. A bundle whose
  checkpoint is written in the format of an earlier draft now reads "Checkpointed, earlier form", not
  "Verified": the receipt says so in one sentence, and the library's detail sits under the checks.
  A mesh receipt's line about records the producer chose keeps its words, followed by that sentence (#4137).

- `deal check` says once when the program carries a newer version of the rules you pinned, names the rules that decide differently, and asks whether to take it. Nothing changes unless you say yes (actionstate#4234).

- The bank account check skips the digests, keys and signatures in an answer file and in more places of a shared copy and a History, so it refuses by chance less often.

- The otel-capsules skill stops and asks before sealing a new ledger where there is a sign one was there before (a key file beside a missing ledger), and seals without asking on a first run; recovery seed otel/01 is now a decline (actionstate#4277).

- The recovery eval accepts three correct refusals of `ard/02`, `ard/08` and `ard/10` whose wording the answer
  patterns missed, decided by Ethan Zhang, 2026-12-30 (actionstate#4278).

- **deal** (#4283): `deal receive` reads an approval statement, the buyer's signed statement to the seller that the person approved a payment within their limit, without the limit; the seller's own page says whose word it is, or that nothing was sent. `deal settle --sent --out FILE` writes it for a seller that keeps records, after the approval and your limits pass, and the buyer's page says what was prepared; a statement that cannot be written never stops the payment, and the same command writes it again. `deal offer` says when its rows leave the seller's page unable to read the payment.

- `deal check` no longer refuses an order, payment, cancel or share check that names the delivery address as `terms.place` once `deal note --kind disclosure` recorded that address as given; the address anywhere else in the check still refuses it, and the refusal names the member that holds the text ([#4288](https://github.com/action-state-group/actionstate/issues/4288)).
- `deal check` names every missing member of a payment or share check in one message ([#4289](https://github.com/action-state-group/actionstate/issues/4289)).

- `deal check` names every missing and every wrong member of its input in one refusal, each with what goes there, repeats no text of the input, and ends with "No check was recorded. This is an input to correct." The deal skill has the agent correct such an input and check again once, instead of stopping ([#4289](https://github.com/action-state-group/actionstate/issues/4289)).
- A payment check with another bank account than the agreed one no longer lists that account as what the agent picked; the pause for the change stays ([#4289](https://github.com/action-state-group/actionstate/issues/4289)).
- A name of fewer than five letters noted as given to the seller refuses the agreed address only where it stands as a word of its own: "Al" no longer blocks a payment to "Calder Yard" ([#4288](https://github.com/action-state-group/actionstate/issues/4288)).

- **deal: a limit, intent or approval is compared with what was sealed** (actionstate#4319). A
  check, an approval answer, an agreement and a settle compare them with what was sealed before
  using them; where they find that they no longer match, or that a sealed record is missing
  with no trace of its removal, they stop, except as said here. A record you removed yourself stops the deal it
  belongs to and no other. A missing record that can't be told to any deal stops no agreed deal:
  while it is missing each check asks, and its card and the agreement name it. After a record is
  lost, a payment is still sent only when all of these hold: the call is part of a payment (its
  check, your answer, the send, or recording its outcome); the record was lost outside the store
  with no trace, not changed; it is certainly another deal's; and no payments are being totalled.
  Every other use still refuses, and a new deal can't be received or agreed, as before this change.
  When the check finds that a sealed record was changed, it stops payments on every deal until it
  is fixed, and the refusal says so.
  Not yet covered: a running total (a total of your earlier payments), offers, agreements, the way
  to pay, the shop, and an older copy of your records put back.

- The demo set-up no longer replaces another Goose in Applications without asking: it asks before it quits or changes anything, stops unless answered `y`, and keeps the replaced copy in `~/ard-goose-before` (#4321).
- The set-up run for the testbed no longer says Action State's witness will be measured when the run uses another (#4336).
- The buy-and-sell run sheet says where the demo's files are when `ARD_DEMO_DIR` is set (#4335).

- The record readers accept a shop's own refund sentences in `terms.conditions.refund_terms`, a phone number, an e-mail address or a word such as "fraudulent" included, up to 2000 characters (actionstate#4323). The person's own known values are still refused there, and every other condition is read as before. Known limit: someone else's number or address passes in this member.
- A payment check takes the shop's own values in those sentences: its domain, links on it, any email address at it, its name and the phone number the deal was opened with, when the shop's refund page is on its own https site (actionstate#4323). The person's own email addresses, numbers and addresses are still refused, also when typed in as the shop's.
- Known limit in those sentences: another person's phone number, email address or street address passes; the person's own, as the deal holds them, are refused (actionstate#4323). The person's own address is found only when it was recorded as disclosed and is written the same way, or when a whole sentence of theirs is repeated.
- The shop's own copy of such a deal is made under the same limits; in that copy a phone number passes only as the one the deal was opened with, written with its country code, or as ten digits grouped 3-3-4 (another local form, such as 020 7946 0958, is still refused there). A number with other digits directly beside it, such as "212 555 0199 24/7", is still refused there; the audit copy stays refused (actionstate#4323).

- The evidence report page (`python -m capsule_viewer.evidence_report`) now says after a checkpoint's
  time that it can be rounded down to the minute, and the x-deal-v1 profile says the same of a copy's
  checkpoint time ([#4325](https://github.com/action-state-group/actionstate/issues/4325)).

- `deal shop` keeps what an ordinary web shop sends to this tool exactly as received and seals it in your deal. At a test shop on this machine it also fills the cart and, after `deal settle --sent`, places one simulated order and compares it with what you approved; on a test payment there, `deal settle --sent` names that order as the next step (actionstate#4340, #4341).

- The deal skill has a page for a purchase at an ordinary web shop, one that keeps no signed records: which pages to keep and when, the refund page read again before every pay check, and what to do when the total changes or an order does not go through. `deal shop seal` prints the sentence the agent says before paying: the shop doesn't sign its side of the purchase (#4341). The pay check and the copy for the shop now take a test shop's own refund page address, which is plain http on this machine. `purchase.md` lists what each command needs the first time.

- `deal verify`: the History card block reports not fully checked or failed; the pass result it could never reach is gone (#4356).

- After you take a newer version of your rules, the next `deal check` says once which version you are on now and which you had (actionstate#4361).

### Added

- `capsulectl deal shop browser`, `deal shop page` and `deal shop submit`: at a test shop on this machine whose page
  offers its checkout as tools to an agent in the browser (WebMCP), record the purchase from the first read to the
  receipt. The payment is recorded as sent before the first submit; a second submit is made only after the shop's review
  step, an unchanged checkout and the person's yes to that very answer (`--review N --yes "WORDS"`), which is sealed; and
  never after a lost or unclear answer. Payment
  data in an answer is never kept. Money is simulated, and no real shop is reached. (#4376)
- `capsulectl deal settle --no-order "THEIR WORDS"`: a test shop's payment is no longer recorded as failed when the shop
  has the order, after `deal shop order` too. When it is not known whether it has, `--status failed` needs the person's
  own word that the shop has none, which is sealed and named in the report. (#4376)

- x-deal-v1: a History card's size class now comes from the deal's total (the smaller of price times
  quantity and what the buyer's rows owe), not from one unit's price. Size classes are corrected at
  the first stamp after the update; a new card is needed to show them. Cards already made still
  verify and read as before. A deal whose offer states no price can now
  get a size class, from what the buyer's rows owe (actionstate#4384).

- **A shop's own article number is no longer taken for a phone number or a private value** (actionstate#4389). When the shop's sealed cart gives that number for that item, the pay check takes it and the copies for others are written, whatever its digits. The same digits as a private value anywhere else in the deal still refuse the copy. An article number that reads as a card number is refused at the pay check, before any payment, and the person hears why.

- On an HFS+ disk, two commands that claimed a deal folder's History card settings at the same moment could end in "belong to another deal database ... (unreadable)", although the folder had one database. The owner file is now read again for up to a tenth of a second before the command refuses (actionstate#4433).

- A shop's confirmation email is also compared with the amount checked for the payment that was sent, shipping and tax included: the output has a second entry, `checked_total`, and when the two agree that line comes first. The comparison with the deal's price stays as it was. With two sent payments the output says that the email was not matched to one of them (actionstate#4441).
- `deal settle --status settled --no-payment-ref` is documented for a shop that showed no order number, not only for a number that looks like a card number. The report's sentence is now "no payment reference recorded, so this payment is not tied to an order number" (actionstate#4441).

- On an x-deal-v1 purchase whose agreed payment row owes more than the item's price, with tax or shipping, a confirmation email's total is compared with that agreed total, and a difference names it ("The agreed total was $30.24"). It was compared with the price alone, so a correct taxed total read as a difference (actionstate#4444).

- The airline-engagement and standard-vendor bootstrap texts name the command that runs those packs today (`capsule-engine-py packs propose`) and say that `judge/` does not run them, instead of pointing to a judge package that was never released (actionstate#4445).

### Changed: the ARD demo's two-wallet program lives in `examples/ard/ln-pay-local/`

- `ln-pay-local` moved here from its own repository, code and warnings unchanged. The runbook's real-rail step installs it from the demo's folder.

- A hyphenated order number in a shop's confirmation email no longer makes the shared copy impossible: pieces of the email's own order number, inside the whole number, are no longer private values (actionstate#4483).

- **One leg is no longer refunded twice by two sends at once** (actionstate#4489): the transaction that stores a refund send refuses it when another send refunding the same payment was stored after it was judged.

- A rules pack the person approved, or installed, is found for a later order without being named: `capsulectl deal pack status` says which pack an order is under, whether it is approved, and what to do next, and the deal skill asks it before the offer. Business rules for an order paid by invoice where the person has them, retail rules otherwise; a withdrawn approval is said and not asked for again ([#4500](https://github.com/action-state-group/actionstate/issues/4500)).
- A payment check that pauses names the rules the order was admitted under, as a passing one does ([#4500](https://github.com/action-state-group/actionstate/issues/4500)).
- How an order is paid is only what the shop's page or the person says: the deal skill asks once when neither does, the refusals that need it say to ask and not to fill it in, and an order or a checkout without it is told as that. An opening can state how the order is paid and whether that is refundable each without the other ([#4502](https://github.com/action-state-group/actionstate/issues/4502)).
- The payment line tells silence on refunds from a no: "refunds not stated" when nobody said, "not refundable" only when that was said. Before, both read "not recorded as refundable". An order by invoice needs no word on refunds ([#4502](https://github.com/action-state-group/actionstate/issues/4502)). What was said of refunds on one way to pay is no longer recorded, or sent to a configured remote check, for another.

- `deal check` no longer says the agent picked a term the seller sets (payment term, bank account, refund and return terms, the test mark) that the user never named: the check's note and the report say there is no record of the user naming it, and the card says "The seller's terms: …" where the offer the seller signed states it, or "The refund terms I read on the shop's page: …" for refund sentences of a deal opened on a refund page of the shop's site (actionstate#4506, actionstate#4482). A delivery or a rate the agent chose is still said as its pick.
- Before a payment is sent, a yes to one term the user never named no longer covers another that has since become material: the check asks again (actionstate#4506).

- The Checkup page says when a period's deals are not fully counted: it draws one sentence from the record's `uncounted` member (seller amounts, records not yet checkpointed, unreadable steps) when a count is above 0 (#732).

- Payment check: compares the amount to be paid with the agreed total.
- A payment checked before the upgrade has to be checked once more before it is paid.

- x-deal-v1: the Go, Rust and Python readers read a dispute copy (`dispute` audience): the `disclosure_yes` record, and `VerifyDisputeCopy` over the whole Evidence Bundle, which refuses a file that is not the one the yes names or that carries a record the yes does not name. Nothing writes one yet; `book.attachments` is not read yet (#3542).

The words and dispute-copy readers also take an inclusion proof that names the `mmr-profile-01`
leaf, which a journal on a new log has; a proof that names no leaf is still read as `cll-02`.

- The terms report page (`terms run`) can save the record it carries; `terms verify` still accepts pages written by released versions.

- A seller's own second recorded act is read as its own (actionstate#4319).

- The share check reads more of what is typed into a copy.

### Changed: the order of a payment in the buy-with-evidence and deal skills

- `buy-with-evidence` step 6 on a capsule host: `deal admit`, `deal agree`, `deal check` for the payment, `deal settle --sent`, then the payment, then `deal settle --status` when it answers. The deal skill's approval rule says a payment also waits for `deal settle --sent`.

- Bank account numbers are recognised in more places.

### Changed: a pay check's `proceed` says whether to pay, its `verdict` whether to ask

- Programs that drive `capsulectl deal check`: decide whether to ask the person by `verdict` ("pass" asks nothing, and a yes to it is refused), and whether to pay by `proceed`. A check that passes can answer `"proceed": false` with a `next`.

### Fixed

- A pay check says to proceed only when the payment would be taken.

- `deal check` of a payment says, after the card, when you have paid this
  seller before but never to this bank account (actionstate#4090). It compares
  with settled payments only, is in no record, card or copy, and **does not
  pause** the payment.

### Added: a deal says which of two equal payments it is making, and stops a third at the check

- When the agreed offer lists the same payment twice (a deposit of $40 and a balance of $40), the payment card says "Payment 1 of 2, $40. $40 is left after this." and then "Balance, $40. This is the last payment.", or that an earlier one was started and its result is not known. The check stops a payment that matches no unpaid one in the offer and says so; `deal settle --sent` counts again. (#3898)
- The rules checker of such a payment is given the agreed offer, so the Everyday Rules 0.4.1 ask for each listed payment, the first included. (#3898)

- At a terminal, a denied `deal check` names the limit that refused once and leaves out the one that passed (actionstate#3964).

- `deal check` for a payment may name the contact details the order's seller is given (`disclosing_to` "counterparty"): one card asks for both, one answer is recorded against the payment and against the telling, and neither happens unless both records hold a yes. This is for a checkout paid at once: an order paid later, by invoice or bank transfer, is asked about apart (#4312).

- `deal shop` can buy at a web shop that offers an interface for agents (UCP, version 2026-04-08, over MCP or REST), up to the shop's own payment page (actionstate#4342). `deal shop search` searches the shop. `deal shop checkout --input` opens a checkout with the user's address, only after the disclosure check, and records what was told. `deal shop checkout --check` compares that checkout with the pay check. `deal shop link` gives the shop's payment link, only after `deal settle --sent` and only while the checkout is still what was approved. The person pays on the shop's page; this tool never pays and never takes payment data. Every answer of the shop is kept and sealed as `shop.checkout`, `shop.page` or `shop.order`.
- One approval leads to one checkout: an address changed after the user's yes needs a new pay check. Once a link was given, no answer says that nothing was paid.
- `terms.conditions.shop_item_id` holds the shop's own id of the item. One shaped like a phone number is sealed only when an answer kept from the shop's interface gives that very id for that item. Known limit: an id whose digits read as a card number is refused before any payment.

- `deal report --share audit` can be made for a deal whose offer names the shop's own refund page (actionstate#4369). The first run writes nothing: it pauses with the sentence for the person, "This copy shows the reader the web address of the shop's refund page, ... That tells them where you bought." After the person was told, `--shop-address-told URL` with that same address writes the copy. Before, this copy was always refused when the page is on the shop's own site; one with a refund page elsewhere was written without a word, and now pauses in the same way.
- In that copy the shop's name, email address and phone number may stand in its refund sentences (`refund_terms`), under the same limits as in the shop's own copy. The person's own email addresses, numbers and addresses still refuse it, there and everywhere else. Known limit: another person's phone number or email address in those sentences passes (actionstate#4369).
- A payment check may name the refund page of a counter-offer the person accepted; it was refused unless the first offer named the same page (actionstate#4369).
- When the delivery place in the agreed offer is all that keeps an audit copy from being written, the refusal says so, and says when the copy for the other side can still be written (actionstate#4369).

- `deal shop order` without `--input` reads the order of a check again, at any
  shop, before and after the payment settled, and keeps the order's status page.
  It never places an order, and an answer with payment data is not kept. A
  settled shop folder stays for 120 days, without its session, and only reads.
- An answer over a shop's UCP interface is kept with its status line and, when
  it is signed, with the headers its signature is checked with. No other header
  is kept, and a copy of the deal for others holds none of them.

### Changed

- In the commands of this repository's plugins (the core `capsulectl bundle` still prints it), writing a bundle, page or History no longer prints "Readers older than capsulectl v0.1.27 or actionstate v0.47.0 will call this file invalid", and the result has no `reader_notice` for it. A reader older than those versions needs an update.

- Some rarely used `deal` flags now say on stderr that a later release removes them, and what to use instead; they still work (#4508). `deal host init`, `deal node checkpoint`, `deal node request` and `deal node respond` say it of the whole command.

### Fixed

- A bank's name written before an account number no longer makes the check say the account is not the same one
  (actionstate#4513). `deal offer` now refuses the name, as `deal check` does. An offer already sealed with it is
  compared by its number. A text that reads as no single account is reported as not compared.

`deal offer` refuses an offer of several pieces whose `price_minor` is what the buyer owes for all of them, naming both figures: `price_minor` is the price of one piece.

- An ordinary shop purchase needs fewer steps:
  - a payment check takes a link to the shop's own page as the offer states it,
    in any condition, instead of refusing it as an identifier;
  - a second order at the same shop no longer waits for a checkpoint of the
    first;
  - with no witness and no host, `deal report` and `deal settlement` make a
    missing checkpoint themselves, on your computer, instead of asking;
  - `deal report` says that a payment is recorded as settled where its line
    still reads `not_due`;
  - `deal tick --unless-scheduled`, which a report asks for, no longer looks up
    the sender's domain of an email that waits for its key. Any other tick does.
- An order is no longer admitted when a record received on an earlier deal with
  the shop was changed on this computer afterwards. It was left out of the count
  before, which could turn a `LIMIT` or a `NO` into a `GO`.

- `deal settlement` and `deal list` say first when a payment is recorded as sent, also before the deal has started (#4564).
- The earlier act a rules pause names is said to be in this deal when it is (#4564).
- A refused email DNS check on an x-deal-v1 deal says the email was not filed (#4564).
- A send recorded as failed is said so where no payment row shows it (#4564).
- A trail line that opens with a warning mark keeps it on the receipt page.

- `deal shop fetch` reads a shop that names its pages in its own way:
  - no address is refused for the names in its query any more. A read carries no
    cookie of the held cart, at a test shop too, so it can't change that cart;
  - it goes to where the shop sends the reader on, within the same shop;
  - once a deal is recorded, it reads the front page, links of the pages it read
    here and addresses the person gave (at a test shop also the product list),
    and asks about any other. An address that stands in a message filed in a deal
    asks, unless a page of the shop links it or it is the front page of a seller
    of an earlier deal;
  - the deal's record commits to where each address was found and to the digest
    of the full address, and the card of a check says how many were neither on the shop's
    pages nor in the person's words.
- `deal shop cart` says when a shop doesn't offer its simulated payment, and
  `deal shop order` checks it again before it sends the address.

- `deal shop fetch`: once a page was opened from a message, links count only on
  the shop's front page, product list and search interface. The refusal of any
  other says why, and that the person can open the link themselves.

- The buyer's own `deal report` says whether a shop reached over UCP signed its
  newest kept answer about the checkout or the order: signed with a key the
  shop lists, not signed, a signature that does not match, or one that could
  not be checked and why. Of a signed answer of a shop on this computer it
  says that the shop ran there. It is worked out from the kept bytes each time, and no copy
  for others holds it.

- One `deal report`, or one `deal settlement`, right after a step is enough for
  every profile, also with a witness, a running schedule or a host: a missing
  checkpoint is made on your computer and nothing is sent to anyone. Both say in
  `witnessed`, and in a sentence, whether a witness has signed for that checkpoint.

- The payment check also checks the stored payment state against the sealed records.

## v0.27.0 (2026-12-12)

Every pull request merged since v0.26.0:

- [#64](https://github.com/action-state-group/evidencebook/pull/64): docs(prd): interop PRD amendments approved 2026-10-19, re-checked on main
- [#657](https://github.com/action-state-group/evidencebook/pull/657): docs(dealprofile): x-deal-v1 is the default, x-deal-v0 is frozen (#626)
- [#660](https://github.com/action-state-group/evidencebook/pull/660): feat(capsulectl): move capsulectl-deal into evidencebook with its history (#610)
- [#687](https://github.com/action-state-group/evidencebook/pull/687): feat(capsulectl): deal node append and records, a node's own book on the deal shelf (#624)
- [#688](https://github.com/action-state-group/evidencebook/pull/688): feat(deal): deal admit seals capsule-engine's admission decision for an x-deal-v1 deal (#626)
- [#690](https://github.com/action-state-group/evidencebook/pull/690): feat: Cadence.HistoryCard2, the shelf's history_card/2 staple (u539) (#626)
- [#694](https://github.com/action-state-group/evidencebook/pull/694): feat(capsulectl): deal init --signing-key-file and --checkpoint-key-file keep an existing key (#624)
- [#695](https://github.com/action-state-group/evidencebook/pull/695): feat(deal): the staple builds history_card/2 only (u539) (#626)
- [#696](https://github.com/action-state-group/evidencebook/pull/696): feat(capsulectl): deal node seal-model-call, a model call as an effect-boundary record of a node book (#624)
- [#698](https://github.com/action-state-group/evidencebook/pull/698): feat(capsulectl): deal node referee receive, a referee's Result checked and sealed into a node book (#624)
- [#699](https://github.com/action-state-group/evidencebook/pull/699): docs(design): check and note on an x-deal-v1 deal, proposed (#626)
- [#700](https://github.com/action-state-group/evidencebook/pull/700): feat(capsulectl): deal node request, respond and reply-check, the evidence-request exchange on a node book (#624)
- [#701](https://github.com/action-state-group/evidencebook/pull/701): feat(deal): deal note on an x-deal-v1 deal, over a local plain event list (#626)
- [#702](https://github.com/action-state-group/evidencebook/pull/702): feat(capsulectl): deal node checkpoint and bundle, a node book's checkpoint and Evidence Bundle (#624)
- [#705](https://github.com/action-state-group/evidencebook/pull/705): fix(capsulectl): card register syncs the statement file before linking it to --out (#697)
- [#706](https://github.com/action-state-group/evidencebook/pull/706): docs(capsulectl): card register sync note and changelog wording (#697)
- [#707](https://github.com/action-state-group/evidencebook/pull/707): feat(deal): deal check and approval on an x-deal-v1 deal (#626)
- [#711](https://github.com/action-state-group/evidencebook/pull/711): feat(dealprofile): CheckActs holds a settled amount to the checked one (#626)
- [#712](https://github.com/action-state-group/evidencebook/pull/712): docs(capsulectl): write-path §13, deal perform, settle and statement on a v1 deal (#626)
- [#715](https://github.com/action-state-group/evidencebook/pull/715): feat(deal): deal perform and deal statement on an x-deal-v1 deal (#626)
- [#717](https://github.com/action-state-group/evidencebook/pull/717): feat(dealprofile): export xdealv1.ChangesDetails (#626)
- [#720](https://github.com/action-state-group/evidencebook/pull/720): ci(capsulectl): split the race tests across ten jobs
- [#721](https://github.com/action-state-group/evidencebook/pull/721): feat(deal): deal settle on an x-deal-v1 deal (#626)
- [#723](https://github.com/action-state-group/evidencebook/pull/723): feat(deal): deal settle --sent asks the check again before money leaves (#718)
- [#725](https://github.com/action-state-group/evidencebook/pull/725): feat(dealprofile): StatusProvider.ReportSnapshot, the report with its payment checks from one read (#626)
- [#726](https://github.com/action-state-group/evidencebook/pull/726): feat: BundleRequest.DisclosureRecordedElsewhere, a bundle that leaves the book unchanged (#626)
- [#727](https://github.com/action-state-group/evidencebook/pull/727): feat(deal): deal report on an x-deal-v1 deal, your own copy (#626)
- [#731](https://github.com/action-state-group/evidencebook/pull/731): feat(deal): shared copies of an x-deal-v1 report, on record before they are written (#626)
- [#733](https://github.com/action-state-group/evidencebook/pull/733): feat(deal): deal list shows x-deal-v1 deals (#626)
- [#734](https://github.com/action-state-group/evidencebook/pull/734): feat(deal): deal report --bundle on an x-deal-v1 deal (#626)
- [#736](https://github.com/action-state-group/evidencebook/pull/736): feat(deal): deal settlement on an x-deal-v1 deal (#626)
- [#738](https://github.com/action-state-group/evidencebook/pull/738): test(deal): goldens of capsule-cli rc47's verify --bundle on deal copies (#735)
- [#740](https://github.com/action-state-group/evidencebook/pull/740): build(capsulectl,report): require capsule-cli rc48 and capsule-viewer go v0.20.0 (#739)
- [#741](https://github.com/action-state-group/evidencebook/pull/741): test(report): mock keychain flags for headless Chrome
- [#742](https://github.com/action-state-group/evidencebook/pull/742): fix(xdealv1): hold a refund to its cancel check's cancelled_amount_minor (#719)
- [#745](https://github.com/action-state-group/evidencebook/pull/745): feat(deal): deal offer decline on an x-deal-v1 offer (#626)
- [#748](https://github.com/action-state-group/evidencebook/pull/748): feat: serve a Terms Pack by the digest of its definition and report over the answer (#606)
- [#749](https://github.com/action-state-group/evidencebook/pull/749): feat(deal): x-deal-v1 is the default deal version (#626)
- [#752](https://github.com/action-state-group/evidencebook/pull/752): fix(deal): deal settle and deal perform take the check id deal check prints (#626)
- [#754](https://github.com/action-state-group/evidencebook/pull/754): feat(capsulectl): serve a Terms Pack by digest and report over the answer (#753)
- [#756](https://github.com/action-state-group/evidencebook/pull/756): feat(rust): serve a Terms Pack by the digest of its definition, with grants, nested fields and set proofs (#746)
- [#757](https://github.com/action-state-group/evidencebook/pull/757): fix(dealprofile): the x-deal-v1 payment check runs on the payment's own legs beside a refund (#722)
- [#759](https://github.com/action-state-group/evidencebook/pull/759): feat(deal): the deal skill teaches x-deal-v1; the x-deal-v0 procedures move to a legacy file (#626)
- [#760](https://github.com/action-state-group/evidencebook/pull/760): fix(deal): deal audit-host reads x-deal-v1 deals (#758)
- [#761](https://github.com/action-state-group/evidencebook/pull/761): test(deal): the unpriced-card test ignores the deal id when it looks for the amount (#730)
- [#763](https://github.com/action-state-group/evidencebook/pull/763): chore(release): crates/evidencebook 0.0.26
- [#765](https://github.com/action-state-group/evidencebook/pull/765): build(capsulectl,report): move capsulectl to capsule-cli rc49, capsule-viewer go v0.22.0 and the library at ae9169d4; report to rc49
- [#766](https://github.com/action-state-group/evidencebook/pull/766): feat(deal): agree to your own x-deal-v1 offer with a party that keeps no records (#762)
- [#768](https://github.com/action-state-group/evidencebook/pull/768): feat(report): carry deal receipts into a settlement report (#764)
- [#769](https://github.com/action-state-group/evidencebook/pull/769): feat(report): Page.IgnoredReceipts lists the receipts no deal cites (#764)
- [#770](https://github.com/action-state-group/evidencebook/pull/770): feat(capsulectl): book report build --receipts carries deal receipts into a settlement report (#764, #767)
- [#772](https://github.com/action-state-group/evidencebook/pull/772): feat(deal): a card checkout's payment on x-deal-v1, under the merchant's order number (#771)
- [#776](https://github.com/action-state-group/evidencebook/pull/776): test(deal): the receipt page check takes the deal-format verdicts from the plugin (#735)
- [#777](https://github.com/action-state-group/evidencebook/pull/777): feat(xdealv1): checkpoint the adjudicator's case book, one per deal (#615)
- [#781](https://github.com/action-state-group/evidencebook/pull/781): feat(xdealv1): CheckCase, CheckCaseRecord and SealRuling, an adjudicator's case rules (#779)
- [#783](https://github.com/action-state-group/evidencebook/pull/783): feat(xdealv1): SharedOperator marks a ruling "not independent (shared operator)" from a controller binding (#780)
- [#784](https://github.com/action-state-group/evidencebook/pull/784): feat(report): Receipt.NotClosed marks a deal that had not closed when the page was built (#778)
- [#785](https://github.com/action-state-group/evidencebook/pull/785): feat(xdealv1): EntryOf, the entry check over a party's copy (#773, #779)
- [#786](https://github.com/action-state-group/evidencebook/pull/786): feat(capsulectl): book report build --receipts takes not_closed (#778)
- [#789](https://github.com/action-state-group/evidencebook/pull/789): ci(capsulectl): run on report/testdata/presentation changes (#778)
- [#792](https://github.com/action-state-group/evidencebook/pull/792): fix(deal): on x-deal-v1, an answer that was not applied authorizes nothing (#790)
- [#793](https://github.com/action-state-group/evidencebook/pull/793): fix(dealprofile): a date in a check's text is not a phone number (#791)
- [#795](https://github.com/action-state-group/evidencebook/pull/795): feat: Cadence.Receipts, the receipts a shelf holds for a checkpoint (#788)
- [#796](https://github.com/action-state-group/evidencebook/pull/796): feat(deal): deal ruling, the adjudicator's verb, and deal dispute --challenge (#773)
- [#800](https://github.com/action-state-group/evidencebook/pull/800): feat: window books, a shelf split into one book per time window (#689)
- [#801](https://github.com/action-state-group/evidencebook/pull/801): feat(deal): deal ruling entries, deal receive of a copy, and share gate fixes (#773, #787)
- [#804](https://github.com/action-state-group/evidencebook/pull/804): docs(xdealv1): RulingAt comes from Shelf.RecordTimeByKey (#803)
- [#806](https://github.com/action-state-group/evidencebook/pull/806): feat(report): View.Coverage states the range a report over time windows covers (#689)
- [#809](https://github.com/action-state-group/evidencebook/pull/809): feat(deal): capsulectl-deal reads its own deal formats on capsule-cli rc50 (#735)
- [#810](https://github.com/action-state-group/evidencebook/pull/810): feat(deal): deal checkpoint proof, a deal book's stamp proof with its witness receipts (#788)
- [#811](https://github.com/action-state-group/evidencebook/pull/811): feat(capsulectl): book stores split by time window, and reports over a range of windows (#689)
- [#813](https://github.com/action-state-group/evidencebook/pull/813): feat(report): Receipts.Gate, the caller's own check of each carried receipt (#735)
- [#815](https://github.com/action-state-group/evidencebook/pull/815): fix(deal): an adjudicator's profile is made with one key; a store keyed otherwise is refused before sealing (#814)
- [#816](https://github.com/action-state-group/evidencebook/pull/816): build(capsulectl,report): release capsulectl v0.1.0-rc50; report to capsule-cli rc50 (#802)
- [#817](https://github.com/action-state-group/evidencebook/pull/817): fix(deal): the share gate reads a card number by its network prefix and the checksum (#787)
- [#820](https://github.com/action-state-group/evidencebook/pull/820): feat: VerifyWitnessReceiptTime, a verified receipt's registration time (#819)
- [#821](https://github.com/action-state-group/evidencebook/pull/821): feat(capsulectl): a new book store is split by month windows (#805)
- [#822](https://github.com/action-state-group/evidencebook/pull/822): feat(deal): a received ruling's stamped time and 'not independent (shared operator)' (#819)
- [#823](https://github.com/action-state-group/evidencebook/pull/823): feat(deal): a receipt says when the checkpoints stopped (capsule-cli#600)
- [#824](https://github.com/action-state-group/evidencebook/pull/824): fix(xdealv1): SharedOperator labels a party's own key with no stamped time
- [#825](https://github.com/action-state-group/evidencebook/pull/825): feat: a window's grace, for a Close over an earlier window (#807)
- [#826](https://github.com/action-state-group/evidencebook/pull/826): feat(deal): capsulectl-deal emits parent-log-witness/v1 in place of x-cadence-witness/v0 (#737)
- [#828](https://github.com/action-state-group/evidencebook/pull/828): feat(capsulectl): a window's grace in capsulectl-book (#807)
- [#829](https://github.com/action-state-group/evidencebook/pull/829): fix: a refused window policy leaves no shelf file (#827)
- [#831](https://github.com/action-state-group/evidencebook/pull/831): docs(deal): the skill teaches receiving a ruling and challenging it
- [#832](https://github.com/action-state-group/evidencebook/pull/832): feat: a bundle recorded elsewhere hands back its disclosure entry (#807)
- [#833](https://github.com/action-state-group/evidencebook/pull/833): feat(goose): the Goose loop reference node runs on capsulectl-deal, its deals on x-deal-v1 (#624)
- [#836](https://github.com/action-state-group/evidencebook/pull/836): feat: a JSONL book continues in a windowed store, root package (#808)
- [#837](https://github.com/action-state-group/evidencebook/pull/837): feat(capsulectl): book window convert, a JSONL book continues in a store split by window (#808)
- [#840](https://github.com/action-state-group/evidencebook/pull/840): build(capsulectl): pin capsule-cli v0.1.0-rc52; a pack lacking keys pins with a notice (capsule-cli#627)
- [#841](https://github.com/action-state-group/evidencebook/pull/841): feat(deal): a buyer's deal seals the task authority the user confirmed (#839)
- [#846](https://github.com/action-state-group/evidencebook/pull/846): feat: a shelf whose windows are its journal, with deal books placed in them (#797)
- [#847](https://github.com/action-state-group/evidencebook/pull/847): feat(capsulectl): a deal store whose journal is split by window (#797)
- [#848](https://github.com/action-state-group/evidencebook/pull/848): feat(report): the coverage banner names each placed deal and states the report's limit (#797)
- [#849](https://github.com/action-state-group/evidencebook/pull/849): fix: a placed deal's coverage line names the deal book once; packfile doc comments (#797)
- [#851](https://github.com/action-state-group/evidencebook/pull/851): build(capsulectl): pin capsule-cli v0.1.0-rc53 and report v0.8.0 (evidencebook-skills#248)
- [#853](https://github.com/action-state-group/evidencebook/pull/853): test(capsulectl): a windowed deal store fixture with ended months, and the CLI path over it (#852)
- [#854](https://github.com/action-state-group/evidencebook/pull/854): feat(rust): register a Standard History card on a SCITT service and check card_registered (#618)
- [#855](https://github.com/action-state-group/evidencebook/pull/855): feat(python): the x-deal-v1 holder's case book rules (#775)
- [#856](https://github.com/action-state-group/evidencebook/pull/856): feat(rust): the x-deal-v1 case book rules (case log id, proof binding, adjudicator receive) (#774)
- [#859](https://github.com/action-state-group/evidencebook/pull/859): feat(python): an adjudicator's case rules and the witness receipt check (#775)
- [#863](https://github.com/action-state-group/evidencebook/pull/863): docs(design): the adjudicator gathers four books, and where it runs (#861)
- [#864](https://github.com/action-state-group/evidencebook/pull/864): docs(capsulectl): witness vs countersign for a deal, and the default witness stated once (#862)
- [#868](https://github.com/action-state-group/evidencebook/pull/868): docs: unpin the Go install lines so they cannot go stale
- [#870](https://github.com/action-state-group/evidencebook/pull/870): feat(report)!: open settlement receipts with capsule-viewer's receipt modules (#869)
- [#873](https://github.com/action-state-group/evidencebook/pull/873): fix(capsulectl): deal compose seals only a refusal's signed members (#872)
- [#874](https://github.com/action-state-group/evidencebook/pull/874): docs(design): what an on-path party can do with witness_receipts (#872)
- [#877](https://github.com/action-state-group/evidencebook/pull/877): feat(deal): the adjudicator gathers four books (#861)
- [#879](https://github.com/action-state-group/evidencebook/pull/879): refactor(rust): cut checkpoints with checkpointed-local-log's cut_checkpoint
- [#880](https://github.com/action-state-group/evidencebook/pull/880): feat(capsulectl): book report build --receipts opens receipts with capsule-viewer's modules; Mesh receipts carried (#869)
- [#881](https://github.com/action-state-group/evidencebook/pull/881): feat(capsulectl): countersign an x-deal-v1 deal (#865)
- [#885](https://github.com/action-state-group/evidencebook/pull/885): feat(deal): the other party's half for an x-deal-v1 keep copy (#850)
- [#886](https://github.com/action-state-group/evidencebook/pull/886): feat(capsulectl): your own x-deal-v1 copy carries the other party's half, and deal verify checks it (#850)
- [#887](https://github.com/action-state-group/evidencebook/pull/887): fix(deal): an x-deal-v1 holder holds a counterparty agreement only in the other role (#884)
- [#889](https://github.com/action-state-group/evidencebook/pull/889): fix(goose): the node's offers carry terms.price_minor, so its deals have a value band on the card (#888)
- [#892](https://github.com/action-state-group/evidencebook/pull/892): fix(deal): read the branch the holder named when the other side forks at its first record (#878)
- [#893](https://github.com/action-state-group/evidencebook/pull/893): feat(capsulectl): answer an adjudicator in full and rule over four books (#861)
- [#894](https://github.com/action-state-group/evidencebook/pull/894): feat(capsulectl): book respond prints the decided refusal reason on stderr only (#580)
- [#896](https://github.com/action-state-group/evidencebook/pull/896): feat(deal): an x-deal-v1 verdict's received_history, in Go, Rust and Python (#666)
- [#897](https://github.com/action-state-group/evidencebook/pull/897): feat(deal): deal check --history, a verified History in the sealed rules check (#666)
- [#900](https://github.com/action-state-group/evidencebook/pull/900): docs(dealprofile): agreeing to an adjudicator agrees to answer its full request (#898)
- [#902](https://github.com/action-state-group/evidencebook/pull/902): feat(xdealv1): agreed_at no later than the first witnessed time (agent-action-capsule#696)
- [#908](https://github.com/action-state-group/evidencebook/pull/908): feat: the front door's record and report calls, Book.RecordAct and Book.EvaluatePack (#895)
- [#909](https://github.com/action-state-group/evidencebook/pull/909): refactor(capsulectl): remove the temporary deal outcome-note seal verb (#462)
- [#910](https://github.com/action-state-group/evidencebook/pull/910): feat(capsulectl): refuse a /3 or /4 card whose deal was agreed after it was witnessed (agent-action-capsule#696)
- [#911](https://github.com/action-state-group/evidencebook/pull/911): feat(deal): the Deal API's deal.open as a root-module package (#899)
- [#912](https://github.com/action-state-group/evidencebook/pull/912): docs(capsulectl): install a release of the two launchers, at the core's version (#895)
- [#913](https://github.com/action-state-group/evidencebook/pull/913): docs(dealprofile): cite public sources, not internal ruling ids (#901)
- [#915](https://github.com/action-state-group/evidencebook/pull/915): test(deal): the slow remote checker test bounds the wait, not the check's own work (#905)
- [#916](https://github.com/action-state-group/evidencebook/pull/916): docs(design): cite rulings by date and public issue, not internal ids (#914)
- [#918](https://github.com/action-state-group/evidencebook/pull/918): refactor(capsulectl): the deal.open verbs call evidencebook's package deal (#899)
- [#921](https://github.com/action-state-group/evidencebook/pull/921): feat(goose): the node's signed settlement disclosure for loop step 06 (#920)
- [#922](https://github.com/action-state-group/evidencebook/pull/922): build(capsulectl): require the evidencebook library at main cc061f0e (#895)
- [#924](https://github.com/action-state-group/evidencebook/pull/924): feat(deal): deal check --history reads a stapled history_card/2 (#666)
- [#926](https://github.com/action-state-group/evidencebook/pull/926): feat(capsulectl): one release carries the core and both plugins, at one version (#895)
- [#927](https://github.com/action-state-group/evidencebook/pull/927): test(report): an Example of the front door's three calls, rendered and sealed (#895)
- [#931](https://github.com/action-state-group/evidencebook/pull/931): refactor(rust): one copy of the inclusion path and consistency proof parts, shared by the substrate and the shelf
- [#932](https://github.com/action-state-group/evidencebook/pull/932): ci: pull requests run fast checks; heavy suites run on main and nightly
- [#933](https://github.com/action-state-group/evidencebook/pull/933): feat(capsulectl): deal tick --now stamps at once, whatever the schedule
- [#934](https://github.com/action-state-group/evidencebook/pull/934): feat: a sent request's record keeps the commitment held for its responder, in Go and Rust
- [#935](https://github.com/action-state-group/evidencebook/pull/935): feat(capsulectl): deal report --html writes an x-deal-v1 deal's receipt page with the binary's own verify report
- [#936](https://github.com/action-state-group/evidencebook/pull/936): docs(design): cite public records, not chat links, and check for them (#861)
- [#939](https://github.com/action-state-group/evidencebook/pull/939): fix(capsulectl): release-build.sh finds GNU tar or says what to install, before it builds (#895)
- [#942](https://github.com/action-state-group/evidencebook/pull/942): feat(deal): refusals name the package's own calls, with Code and Args (#899)
- [#943](https://github.com/action-state-group/evidencebook/pull/943): feat(xdealv1): DecideCase reports whether a disputed row is decided by the disputed side's own word
- [#945](https://github.com/action-state-group/evidencebook/pull/945): refactor(capsulectl): word package deal's coded refusals in the CLI's terms (#899)
- [#946](https://github.com/action-state-group/evidencebook/pull/946): test(capsulectl): fix main's red checks (#941): the refused edited-receipt page; a pin that names no anchor
- [#949](https://github.com/action-state-group/evidencebook/pull/949): test: assert respond flood progress, not wall-clock latency (#938)
- [#951](https://github.com/action-state-group/evidencebook/pull/951): fix(capsulectl): the x-deal-v1 page shows local times and one witness line (capsule-viewer#423, #424)
- [#952](https://github.com/action-state-group/evidencebook/pull/952): feat(capsulectl): deal ruling check reports whether a dispute is decided by the disputed side's own word; deal ruling --decided-by rules only on that
- [#954](https://github.com/action-state-group/evidencebook/pull/954): fix(capsulectl): an x-deal-v1 payment counts as an earlier payment to its merchant; Everyday Rules limits tested on v1 (#890)
- [#957](https://github.com/action-state-group/evidencebook/pull/957): feat(deal): a History card carries a cll witness's anchor receipt, and verify checks it (#891)
- [#959](https://github.com/action-state-group/evidencebook/pull/959): fix(canary): sign the witness read with the log's checkpoint key
- [#960](https://github.com/action-state-group/evidencebook/pull/960): feat(capsulectl): deal tick bounds the time it spends delivering pending checkpoints (#937)
- [#964](https://github.com/action-state-group/evidencebook/pull/964): feat(deal): x-deal-v0 copies carry no witness chain (u225, #958)
- [#965](https://github.com/action-state-group/evidencebook/pull/965): fix(deal): a witness that timed out reads as slow, never as a consent ask
- [#969](https://github.com/action-state-group/evidencebook/pull/969): fix(capsulectl): an x-deal-v0 history act with a broken link to its check marks the rules history incomplete (#955)
- [#970](https://github.com/action-state-group/evidencebook/pull/970): refactor(deal): deal check --history reads a stapled history_card/2 only (#962)
- [#971](https://github.com/action-state-group/evidencebook/pull/971): build(deps): draw the receipt page with capsule-viewer 8fe749b (capsule-viewer#437)
- [#972](https://github.com/action-state-group/evidencebook/pull/972): build(deps): repin capsulectl to capsule-engine 4a490697 (Everyday 0.3.10) and capsule-cli 16ec5bc9 (DeliverWitnessBy)
- [#974](https://github.com/action-state-group/evidencebook/pull/974): build(deps): the receipt page names capsuleviewer.receipt.wording.en/v1 (capsule-viewer#438)
- [#975](https://github.com/action-state-group/evidencebook/pull/975): feat(deal): the deal-book acts as library calls (#899 phase 2a)
- [#980](https://github.com/action-state-group/evidencebook/pull/980): test(pre-push): race only the packages a change reaches
- [#981](https://github.com/action-state-group/evidencebook/pull/981): feat(deal): the rest of the Deal API: check, the journal writer, the payer leg (#899 phase 3a)
- [#986](https://github.com/action-state-group/evidencebook/pull/986): refactor(capsulectl): the deal-book verbs call package deal (#899 phase 2b)
- [#987](https://github.com/action-state-group/evidencebook/pull/987): build(deps): draw the x-deal-v1 receipt with Steven's design (capsule-viewer#442)
- [#988](https://github.com/action-state-group/evidencebook/pull/988): refactor(capsulectl): the journal verbs call package deal (#899 phase 3b)
- [#989](https://github.com/action-state-group/evidencebook/pull/989): fix(deal): a standing intent never authorizes an act whose rules could not evaluate a measured cap (#982)
- [#990](https://github.com/action-state-group/evidencebook/pull/990): fix(deal): the Rust and Python walks escalate a standing-intent act on a verdict with no rules block (#983)
- [#991](https://github.com/action-state-group/evidencebook/pull/991): build(deps): repin capsulectl to capsule-cli ce4147ff (a continuity 409 is re-armed once)
- [#992](https://github.com/action-state-group/evidencebook/pull/992): build(deps): repin capsulectl to capsule-cli 052a8a6a (a continuity 409 refused again is re-anchored)
- [#994](https://github.com/action-state-group/evidencebook/pull/994): build(deps): repin capsule-viewer to bebf078 (the x-deal-v0 receipt lines, capsule-viewer#444); test the receipt seal's other cases (#993)
- [#1004](https://github.com/action-state-group/evidencebook/pull/1004): fix(deal): the withheld bundle shows a payment record's settlement leg (#998)
- [#1005](https://github.com/action-state-group/evidencebook/pull/1005): docs(design): the disclosure pack profile v0 (#117)
- [#1006](https://github.com/action-state-group/evidencebook/pull/1006): feat(capsulectl): an x-deal-v0 receipt page draws with capsule-viewer's receipt modules (#869, EB2a)
- [#1009](https://github.com/action-state-group/evidencebook/pull/1009): feat: hold a peer bundle a Close relied on, and read the held store (#116 PR 1)
- [#1010](https://github.com/action-state-group/evidencebook/pull/1010): docs(skills): capsulectl's book and deal skills become one agent skill on five verbs (#995)
- [#1016](https://github.com/action-state-group/evidencebook/pull/1016): feat(doctor): the probe asks history_card/2, not the retired history_card/1 (#1011)
- [#1017](https://github.com/action-state-group/evidencebook/pull/1017): fix: a window in its grace takes the held_bundle its citing Close relies on (#116)
- [#1018](https://github.com/action-state-group/evidencebook/pull/1018): feat: the subject convention v0, subject_root, subject_close and subject_bundle/0 (#116 PR 3)
- [#1020](https://github.com/action-state-group/evidencebook/pull/1020): feat(book): book acknowledge and book rebut; book close reports its held_bundle (#116 PR 4)
- [#1022](https://github.com/action-state-group/evidencebook/pull/1022): feat(deal): carry the countersigned copy in the x-deal-v1 receipt page (#1015)
- [#1023](https://github.com/action-state-group/evidencebook/pull/1023): feat(capsulectl): an x-deal-v0 receipt page can say the holder's book's witness time (#869, EB2a-2)
- [#1024](https://github.com/action-state-group/evidencebook/pull/1024): feat: SubjectsOfRecord, the subject a verified bundle record is a member of (#116 PR 6)
- [#1027](https://github.com/action-state-group/evidencebook/pull/1027): refactor(deal-skill): move the scenario procedures into reference files (#1025)
- [#1029](https://github.com/action-state-group/evidencebook/pull/1029): feat(report): file each claim's receipt under the subject of the records it cites (#116 PR 6)
- [#1033](https://github.com/action-state-group/evidencebook/pull/1033): feat(capsulectl): carry the countersigner row's independent_of to the receipt page (#1019)
- [#1034](https://github.com/action-state-group/evidencebook/pull/1034): fix(capsulectl): a claim with no source note names whose it is; a seller's agent claims are not the buyer's unverified claims (#680)
- [#1037](https://github.com/action-state-group/evidencebook/pull/1037): feat(capsulectl): capsulectl-deal writes a recorded absence as recorded_absence (#116 PR 2)
- [#1039](https://github.com/action-state-group/evidencebook/pull/1039): fix(deal-skill): ask with approval_text when the user presses the button after a pass (#1030)
- [#1042](https://github.com/action-state-group/evidencebook/pull/1042): perf(ci): run capsulectl's local test passes as a queue over one binary per package
- [#1043](https://github.com/action-state-group/evidencebook/pull/1043): feat(ci): run the pull request workflows on this machine with act
- [#1044](https://github.com/action-state-group/evidencebook/pull/1044): perf(capsulectl): race the tests without instrumenting modernc's SQLite
- [#1045](https://github.com/action-state-group/evidencebook/pull/1045): feat: ReadShelfWindowFrom; a shelf opens a log without a probe of its own (#1040)
- [#1046](https://github.com/action-state-group/evidencebook/pull/1046): perf(capsulectl): scan the page gate's script and style elements in one linear pass (#1040)
- [#1047](https://github.com/action-state-group/evidencebook/pull/1047): perf(capsulectl): read a deal's window on the session's handle (#1040)
- [#1048](https://github.com/action-state-group/evidencebook/pull/1048): test(capsulectl): delete five internal/deal tests another test already covers
- [#1050](https://github.com/action-state-group/evidencebook/pull/1050): feat(ci): the pre-push check runs every pull request job locally
- [#1051](https://github.com/action-state-group/evidencebook/pull/1051): build(capsulectl): prepare capsulectl/v0.1.1 (#1049)
- [#1052](https://github.com/action-state-group/evidencebook/pull/1052): perf(ci): skip plain runs the race job already covers on pull requests
- [#1053](https://github.com/action-state-group/evidencebook/pull/1053): fix(ci): ci-local runs a matrix in parallel when max-parallel is an expression
- [#1057](https://github.com/action-state-group/evidencebook/pull/1057): perf(ci): capsulectl runs its race shards ten at a time on push to main
- [#1059](https://github.com/action-state-group/evidencebook/pull/1059): chore: add .asg-local-check naming the documented pre-push check
- [#1060](https://github.com/action-state-group/evidencebook/pull/1060): feat(deal): an x-deal-v1 buyer's intent names the seller by commitment (#1031)
- [#1062](https://github.com/action-state-group/evidencebook/pull/1062): test: delete seven duplicate tests and run the holder scenarios once
- [#1063](https://github.com/action-state-group/evidencebook/pull/1063): feat(capsulectl): a buyer's x-deal-v1 opening names the seller, and its agreement cites it (#1031)
- [#1066](https://github.com/action-state-group/evidencebook/pull/1066): feat(deal): an x-deal-v1 copy carries the offer it rests on (#1065)
- [#1070](https://github.com/action-state-group/evidencebook/pull/1070): test(subject): shared vectors for the Rust and Python ports of the subject convention (#1012, #1013)
- [#1076](https://github.com/action-state-group/evidencebook/pull/1076): feat(python): the subject convention v0, byte for byte with Go (#1013)
- [#1078](https://github.com/action-state-group/evidencebook/pull/1078): feat(capsulectl): the witnessed member names the witness row's independent_of (#1073)
- [#1080](https://github.com/action-state-group/evidencebook/pull/1080): fix(deal): a History card with no deal writes deals: [] (#1074)
- [#1086](https://github.com/action-state-group/evidencebook/pull/1086): fix(ci-local): fetch each action once before act starts, so concurrent jobs never race its cache (#1061)
- [#1088](https://github.com/action-state-group/evidencebook/pull/1088): fix: read statements by exact member names, the same before and after reopen (#1072)
- [#1089](https://github.com/action-state-group/evidencebook/pull/1089): build(capsulectl): prepare capsulectl/v0.1.2 (evidencebook-skills#444)
- [#1090](https://github.com/action-state-group/evidencebook/pull/1090): test(limits): bound the limit checks' work, not their wall clock (#1077)
- [#1091](https://github.com/action-state-group/evidencebook/pull/1091): feat(capsulectl): deal tick names each delivered and pending checkpoint's tick (#1083)
- [#1093](https://github.com/action-state-group/evidencebook/pull/1093): ci: race and test from a process queue, one process per CPU (#1079)
- [#1094](https://github.com/action-state-group/evidencebook/pull/1094): feat(capsulectl): an x-deal-v1 copy carries the offer, and its receipt shows the item (#1065)
- [#1096](https://github.com/action-state-group/evidencebook/pull/1096): fix(capsulectl-book): vendor capsule-viewer go/v0.28.0's History card module, which draws /3 and /4 cards (#1075)
- [#1097](https://github.com/action-state-group/evidencebook/pull/1097): build(capsulectl): pin capsule-viewer at #528 so a v0 copy without a receipt says file-no-receipt (#1095)
- [#1098](https://github.com/action-state-group/evidencebook/pull/1098): build: require agent-action-capsule go v0.25.0, so the Result gate admits subject_bundle (#1092)
- [#1111](https://github.com/action-state-group/evidencebook/pull/1111): feat(capsulectl): a /3 or /4 card reads a deal's disputes as of its anchor (#1087)
- [#1113](https://github.com/action-state-group/evidencebook/pull/1113): feat(deal): x-deal-v1 audit copies for an outside reader (#1058)
- [#1115](https://github.com/action-state-group/evidencebook/pull/1115): feat(capsulectl): deal report --share audit writes an x-deal-v1 audit copy (#1058)
- [#1116](https://github.com/action-state-group/evidencebook/pull/1116): test(capsulectl): the witnessed sample marks Action State's witness as its own (evidencebook-skills#479)
- [#1121](https://github.com/action-state-group/evidencebook/pull/1121): ci(capsulectl): run the x-deal-v1 receipt page tests in Chrome (#1117)
- [#1122](https://github.com/action-state-group/evidencebook/pull/1122): fix(capsulectl): deal report --share audit writes an audit copy of a paid deal (#1120)
- [#1124](https://github.com/action-state-group/evidencebook/pull/1124): feat(capsulectl): book doctor --probe asks history_card/2 (#1011)
- [#1125](https://github.com/action-state-group/evidencebook/pull/1125): build(capsulectl): bump capsule-viewer/go to main 1e67f4fa and require capsule-cli v0.1.3 (#1118)
- [#1126](https://github.com/action-state-group/evidencebook/pull/1126): feat(capsulectl-deal): deal offer --help lists the input's members and carries a working example (#1119)
- [#1127](https://github.com/action-state-group/evidencebook/pull/1127): fix(capsulectl-deal): the share gate reads a merchant order's payment_ref against the held values (#1123)
- [#1129](https://github.com/action-state-group/evidencebook/pull/1129): feat: a host stamps many holders' shelves with one witness request per interval (#1085)
- [#1130](https://github.com/action-state-group/evidencebook/pull/1130): fix(capsulectl-deal): verify reads a sent offer file and says what checks a deal profile (#1128)
- [#1131](https://github.com/action-state-group/evidencebook/pull/1131): test(deal): cut the race pass's CPU where no check is lost (#1079)
- [#1132](https://github.com/action-state-group/evidencebook/pull/1132): feat(capsulectl): deal host init and join, profiles stamped through one host (#1085)
- [#1133](https://github.com/action-state-group/evidencebook/pull/1133): test(capsulectl,report): result build seals subject_bundle and its readers take it (#1092)
- [#1135](https://github.com/action-state-group/evidencebook/pull/1135): feat(rust): the subject convention v0, as Go writes and reads it (#1012)
- [#1145](https://github.com/action-state-group/evidencebook/pull/1145): test: share the type-checked package and each party's migrated shelf under -race (#1079)
- [#1146](https://github.com/action-state-group/evidencebook/pull/1146): feat: deal pages and the report SDK pass verifierHint to capsule-viewer (#1144)
- [#1147](https://github.com/action-state-group/evidencebook/pull/1147): docs(design): Mesh's held store for #116 item 8, resolved as not moved
- [#1154](https://github.com/action-state-group/evidencebook/pull/1154): build(rust): move agent-action-capsule to the published 0.15.0
- [#1157](https://github.com/action-state-group/evidencebook/pull/1157): ci(deps): Dependabot version updates for pinned ASG libraries
- [#1158](https://github.com/action-state-group/evidencebook/pull/1158): ci: check out sibling repositories at their default branch head and record the SHAs
- [#1159](https://github.com/action-state-group/evidencebook/pull/1159): test: run the subject and x-deal-v1 differentials in parallel chunks (#1152, #1153)
- [#1161](https://github.com/action-state-group/evidencebook/pull/1161): feat(capsulectl): book report build names the re-check command on its pages (#1144)
- [#1162](https://github.com/action-state-group/evidencebook/pull/1162): docs(readme): drop company product names; a runnable install and use program
- [#1165](https://github.com/action-state-group/evidencebook/pull/1165): docs: README and GUIDE agree on what an anonymous request is answered (#1160)
- [#1167](https://github.com/action-state-group/evidencebook/pull/1167): test: pin capsule-viewer/go at c427e82c; receipt tests and goldens follow the one-template receipt (#1166)
- [#1168](https://github.com/action-state-group/evidencebook/pull/1168): feat(capsulectl): deal history --html draws the sent-History page (#1143)
- [#1169](https://github.com/action-state-group/evidencebook/pull/1169): fix(capsulectl): a deal page built as a sent copy tells the viewer it is shared (#1156)
- [#1171](https://github.com/action-state-group/evidencebook/pull/1171): fix(report): report pages print named UTC, not the reader's zone (#1170)
- [#1173](https://github.com/action-state-group/evidencebook/pull/1173): test(capsulectl): pin what a killed or restored book does to the witness chain (#1172)
- [#1175](https://github.com/action-state-group/evidencebook/pull/1175): feat(deal): a keep copy's book.opening carries the buyer's intent and the seller's name openings (#1174, 1 of 2)
- [#1176](https://github.com/action-state-group/evidencebook/pull/1176): feat(capsulectl): a keep copy carries the buyer's opening, so the receipt can name the seller (#1174, 2 of 2)
- [#1177](https://github.com/action-state-group/evidencebook/pull/1177): docs(design): list the checkpoint_equivocation citing record in the Mesh held-store note (#116, 3 of 3)
- [#1178](https://github.com/action-state-group/evidencebook/pull/1178): feat(disclosure): rename the default policy to "evidencebook default v1" (#1163)
- [#1179](https://github.com/action-state-group/evidencebook/pull/1179): ci(leak-lint): never print matched lines in CI
- [#1181](https://github.com/action-state-group/evidencebook/pull/1181): feat(deal): the card names which limit an order is over (#1180)
- [#1183](https://github.com/action-state-group/evidencebook/pull/1183): test(capsulectl): book and deal tests remove their temp folders when interrupted too (#1182)
- [#1187](https://github.com/action-state-group/evidencebook/pull/1187): feat(deal): a settle record carries the rail its payment ran on (#1185, 1 of 2)
- [#1188](https://github.com/action-state-group/evidencebook/pull/1188): feat(deal): the report says when a ruling's adjudicator shares an operator with a party (#1186)
- [#1189](https://github.com/action-state-group/evidencebook/pull/1189): feat(capsulectl): deal settle --rail seals the rail a payment ran on (#1185, 2 of 2)
- [#1191](https://github.com/action-state-group/evidencebook/pull/1191): feat(deal): the payment line says "on the <rail> rail" (evidencebook-skills#674, item 3)
- [#1193](https://github.com/action-state-group/evidencebook/pull/1193): fix(leak-lint): sync verdict text from checkpointed-local-log
- [#1199](https://github.com/action-state-group/evidencebook/pull/1199): fix(capsulectl-deal): the share gate takes a receipt's ruling id out like the deal's own id (#663)
- [#1200](https://github.com/action-state-group/evidencebook/pull/1200): ci: run the leak-lint unit tests on pull requests (#1192)
- [#1201](https://github.com/action-state-group/evidencebook/pull/1201): fix(capsulectl-deal)!: an asked deal tick retries a timed-out witness delivery at once (#1195)
- [#1203](https://github.com/action-state-group/evidencebook/pull/1203): feat(report)!: check a Result against the bundle's records with capsule-cli's CheckRecords gate (capsule-cli#473)
- [#1205](https://github.com/action-state-group/evidencebook/pull/1205): perf(pre-push): run internal/deal's race pass beside ci-local (#1198)
- [#1207](https://github.com/action-state-group/evidencebook/pull/1207): feat(capsulectl)!: check a Result with capsule-cli's CheckRecords gate (capsule-cli#473)
- [#1213](https://github.com/action-state-group/evidencebook/pull/1213): feat(report): verify and render a report over a set of case books (#1210, 1 of 2)
- [#1214](https://github.com/action-state-group/evidencebook/pull/1214): feat(capsulectl-book): one book per source case, with the person it is about (#1209)
- [#1215](https://github.com/action-state-group/evidencebook/pull/1215): feat(capsulectl-book): one Result and one bundle over many case books (#1210, 2 of 2)
- [#1220](https://github.com/action-state-group/evidencebook/pull/1220): feat(capsulectl-book): record append puts daily_run and case rows in a book for a report's calendar (#1217, #173)
- [#1221](https://github.com/action-state-group/evidencebook/pull/1221): fix(capsulectl-book): name the 8 MiB bundle limit for every bundle (#1216)
- [#1222](https://github.com/action-state-group/evidencebook/pull/1222): feat(report): a case set states the UTC period it covers (#1219, 1 of 2)
- [#1223](https://github.com/action-state-group/evidencebook/pull/1223): feat(capsulectl-book): book case set seal selects the case books of a UTC period (#1219, 2 of 2)
- [#1225](https://github.com/action-state-group/evidencebook/pull/1225): feat: an Evidence Bundle has its own size limit, 64 MiB; a reply stays at 8 MiB (#1224, 1 of 2)
- [#1228](https://github.com/action-state-group/evidencebook/pull/1228): feat(report): a case set reads imported beside other published records and gives the page each case's day (#1227, 1 of 2)
- [#1231](https://github.com/action-state-group/evidencebook/pull/1231): fix(report): a keyed chart that selects no rows writes values as an empty list (#1226)
- [#1232](https://github.com/action-state-group/evidencebook/pull/1232): feat(capsulectl-book): a bundle over the limit says how many cases fit; the bundle limit is 64 MiB (#1224, 2 of 2)
- [#1235](https://github.com/action-state-group/evidencebook/pull/1235): fix(capsulectl-book): close a period that ends before the book's first record as an empty window (#1234)
- [#1247](https://github.com/action-state-group/evidencebook/pull/1247): chore(capsulectl): pin capsule-viewer/go at v0.30.0, with the page and receipt fixes (capsule-cli#700)
- [#1249](https://github.com/action-state-group/evidencebook/pull/1249): test(testtmp): the signal tests no longer write 3000 files before the child signals ready (#1248)
- [#1250](https://github.com/action-state-group/evidencebook/pull/1250): chore(capsulectl): require capsule-cli v0.1.4 for the capsulectl/v0.1.4 release (capsule-cli#700)
- [#1251](https://github.com/action-state-group/evidencebook/pull/1251): feat(report): a page over a case set carries each case's first-source day as caseDays (#1227, 2 of 3)
- [#1252](https://github.com/action-state-group/evidencebook/pull/1252): feat(capsulectl-book): a case-set Result reads imported beside the holder's own records, with each case's day on the page (#1227, 3 of 3)
- [#1255](https://github.com/action-state-group/evidencebook/pull/1255): ci(leak-lint): run on pull_request instead of pull_request_target (#1253)
- [#1258](https://github.com/action-state-group/evidencebook/pull/1258): feat(capsulectl-deal): deal check says each rules finding in the card's words (#1241)
- [#1261](https://github.com/action-state-group/evidencebook/pull/1261): ci(capsulectl): run the case-set Imported-stamp test in the Chrome step (#1253)
- [#1264](https://github.com/action-state-group/evidencebook/pull/1264): fix(capsulectl-book): case set seal's help says --payloads none withholds every payload (#1260)
- [#1265](https://github.com/action-state-group/evidencebook/pull/1265): fix(report): a case-set key mismatch never names the bundle's anchor key (#1263)
- [#1266](https://github.com/action-state-group/evidencebook/pull/1266): ci(capsulectl): run the three internal/book tests whose Chrome assertions CI skipped (#1262)
- [#1270](https://github.com/action-state-group/evidencebook/pull/1270): fix(capsulectl-book): report check names a changed page's cause and finds earlier-window seals (#1267, #1269)
- [#1271](https://github.com/action-state-group/evidencebook/pull/1271): fix(capsulectl-book): report coverage prints a case set's period beside its selection (#1268)
- [#1277](https://github.com/action-state-group/evidencebook/pull/1277): fix(capsulectl-book): book close names a period that runs across windows (#1275)
- [#1280](https://github.com/action-state-group/evidencebook/pull/1280): fix(capsulectl-book): a store made by book window init alone names its missing artifact store (#1276)
- [#1281](https://github.com/action-state-group/evidencebook/pull/1281): feat(capsulectl-deal)!: remove deal open and deal sale (#1279)
- [#1285](https://github.com/action-state-group/evidencebook/pull/1285): feat(capsulectl-book): record append adjudication seals human re-grade calendar rows (#1283)
- [#1286](https://github.com/action-state-group/evidencebook/pull/1286): feat(capsulectl-book)!: record append daily-run and case require --pack (#1284)
- [#1287](https://github.com/action-state-group/evidencebook/pull/1287): test(capsulectl): accept the downgraded receipt line with or without the emoji
- [#1299](https://github.com/action-state-group/evidencebook/pull/1299): build(capsulectl,report): pin capsule-viewer/go at ed9b0902 for the EU AI Act page (evidencebook-skills#754)
- [#1302](https://github.com/action-state-group/evidencebook/pull/1302): docs(claude): add the extend-before-adding test to the rules
- [#1303](https://github.com/action-state-group/evidencebook/pull/1303): fix(report): put the case-set notice after the report, not above it (#1300)
- [#1306](https://github.com/action-state-group/evidencebook/pull/1306): test(report): wait for the page's verification in the zone test (#1304)
- [#1307](https://github.com/action-state-group/evidencebook/pull/1307): test(report): wait for the page's verification in the informational test (#1305)
- [#1308](https://github.com/action-state-group/evidencebook/pull/1308): build(capsulectl): pin evidencebook/report at main 871b0904 for the case-set notice move (#1301)
- [#1309](https://github.com/action-state-group/evidencebook/pull/1309): feat(deal): the counterparty's copy keeps item, amount and order number
- [#1310](https://github.com/action-state-group/evidencebook/pull/1310): refactor(report): call agent-action-capsule's Result-root gate (#1237)
- [#1313](https://github.com/action-state-group/evidencebook/pull/1313): feat(capsulectl): group book and deal --help by verb (capsule-cli#712)
- [#1316](https://github.com/action-state-group/evidencebook/pull/1316): refactor!: root package, core crate and core wheel carry no engine or deal profile (#1282)
- [#1318](https://github.com/action-state-group/evidencebook/pull/1318): fix(capsulectl): book --help calls the record verb's re-grade blind (#1315)
- [#1323](https://github.com/action-state-group/evidencebook/pull/1323): chore(capsulectl): pin capsule-cli v0.1.5 and capsule-viewer go v0.31.0 for capsulectl/v0.1.5 (capsule-cli#710)
- [#1328](https://github.com/action-state-group/evidencebook/pull/1328): ci(capsulectl): core-main stages capsulectl-presentation for the page step (#1327)
- [#1329](https://github.com/action-state-group/evidencebook/pull/1329): feat: backfilled case records are committed at the case's stated time, marked in each record (#1325)
- [#1333](https://github.com/action-state-group/evidencebook/pull/1333): fix(capsulectl): a cancelled, never-sent offer is not an earlier dealing (#1331)
- [#1335](https://github.com/action-state-group/evidencebook/pull/1335): feat: the sealer states a record's time marker on its Capsule (#1330)
- [#1339](https://github.com/action-state-group/evidencebook/pull/1339): feat: the book sealer states evidence_time_marker {"rule":1} on every record it seals (#1336)
- [#1345](https://github.com/action-state-group/evidencebook/pull/1345): test(report): accept the viewer's rule wording beside the term wording
- [#1346](https://github.com/action-state-group/evidencebook/pull/1346): fix(capsulectl): the deal view module is checked on capsule-viewer's registry, not removed capsule-cli helpers
- [#1348](https://github.com/action-state-group/evidencebook/pull/1348): feat(capsulectl): build a standard_history/5 card behind --derivation (Refs #866)
- [#1350](https://github.com/action-state-group/evidencebook/pull/1350): feat(capsulectl): an x-deal-v1 Studio replay of ten sticker trades with the price-changed sale's dispute and ruling
- [#1352](https://github.com/action-state-group/evidencebook/pull/1352): feat: x-deal-v1 settle seals the payee's Lightning preimage in the journal (#1347)
- [#1360](https://github.com/action-state-group/evidencebook/pull/1360): feat(capsulectl): standard_history/5 is the History card default; Goose asks history_card/2 only (Fixes #996)
- [#1361](https://github.com/action-state-group/evidencebook/pull/1361): feat(capsulectl): gate deal settle --sent through the check-plugin/v0 contract
- [#1362](https://github.com/action-state-group/evidencebook/pull/1362): feat: prune the deal cadence store's per-tick checkpoint copies on the write path
- [#1364](https://github.com/action-state-group/evidencebook/pull/1364): feat: prune the cadence store's statement copies in the Python and Rust shelf writers (Fixes #1359)
- [#1366](https://github.com/action-state-group/evidencebook/pull/1366): fix(test): bound and drain the interop differential children's pipes
- [#1367](https://github.com/action-state-group/evidencebook/pull/1367): feat(adapter/ucp): read the evidence_link extension (Fixes #1353)
- [#1368](https://github.com/action-state-group/evidencebook/pull/1368): feat(deal): a payer settle leg states the buyer's counterparty_class (Fixes #1349)
- [#1371](https://github.com/action-state-group/evidencebook/pull/1371): feat(release-set): manifest, format and drift check (C9, step 1)
- [#1372](https://github.com/action-state-group/evidencebook/pull/1372): feat(capsulectl): carry the offer in the x-deal-v1 seller commit check input (Refs #1354)
- [#1373](https://github.com/action-state-group/evidencebook/pull/1373): fix(capsulectl): pin the root module at main, past the time marker
- [#1376](https://github.com/action-state-group/evidencebook/pull/1376): feat: recover a send's check record from the binding committed with it (Fixes #1365)
- [#1377](https://github.com/action-state-group/evidencebook/pull/1377): feat(deal): a send commits a caller's binding in its own row (Refs #1365)
- [#1378](https://github.com/action-state-group/evidencebook/pull/1378): fix(report): name a report page by its presentation title
- [#1381](https://github.com/action-state-group/evidencebook/pull/1381): fix(capsulectl): require the report module that names a page by its title
- [#1383](https://github.com/action-state-group/evidencebook/pull/1383): docs(deal): tell the agent to set who.profile_id for a DNS-AID seller
- [#1385](https://github.com/action-state-group/evidencebook/pull/1385): fix(capsulectl): rule the Studio replay's dispute on a seller-owed charged_as_agreed row
- [#1389](https://github.com/action-state-group/evidencebook/pull/1389): fix(capsulectl)!: refuse a ruling against the side the finding does not allow
- [#1394](https://github.com/action-state-group/evidencebook/pull/1394): ci: make the pre-push check light; the full suite runs on pull_request CI
- [#1397](https://github.com/action-state-group/evidencebook/pull/1397): fix(ci): list changed paths unquoted so non-ASCII paths select their jobs
- [#1399](https://github.com/action-state-group/evidencebook/pull/1399): chore(deps): group capsule-viewer/go and capsule-cli apart in Dependabot
- [#1402](https://github.com/action-state-group/evidencebook/pull/1402): docs(deal-skill): point at the base capsulectl skill for the ask transport
- [#1405](https://github.com/action-state-group/evidencebook/pull/1405): refactor: take the store from capsule-evidence go/store
- [#1406](https://github.com/action-state-group/evidencebook/pull/1406): ci: faster pre-push for internal/deal, and fix its changed-path list
- [#1408](https://github.com/action-state-group/evidencebook/pull/1408): chore(deps): skip the Dependabot cooldown for the ASG Go modules
- [#1409](https://github.com/action-state-group/evidencebook/pull/1409): fix(xdealv1): add DecideCaseOwedBy, which holds the owing side to the disputed row
- [#1410](https://github.com/action-state-group/evidencebook/pull/1410): chore(deps): Bump github.com/action-state-group/capsule-viewer/go from 0.30.1-0.20261204030441-ed9b09029f92 to 0.32.0 in /report in the capsule-viewer group
- [#1411](https://github.com/action-state-group/evidencebook/pull/1411): chore(deps): Bump github.com/action-state-group/capsule-viewer/go from 0.31.0 to 0.32.0 in /capsulectl in the capsule-viewer group
- [#1413](https://github.com/action-state-group/evidencebook/pull/1413): test: check the Goose mailbox's reply limit in Go
- [#1416](https://github.com/action-state-group/evidencebook/pull/1416): ci: race internal/deal in pull_request shards, not in pre-push
- [#1418](https://github.com/action-state-group/evidencebook/pull/1418): feat(deal): add deal report --guest-run for a guest run's receipt page
- [#1419](https://github.com/action-state-group/evidencebook/pull/1419): chore(deps): Bump github.com/action-state-group/capsule-cli from 0.1.6-0.20261206170036-9acb91c6644a to 0.1.6 in /capsulectl in the capsule-cli group
- [#1421](https://github.com/action-state-group/evidencebook/pull/1421): refactor: take the Rust and Python stores from capsule-evidence
- [#1422](https://github.com/action-state-group/evidencebook/pull/1422): test(goose): wait for the absence deadline instead of sleeping 130s
- [#1423](https://github.com/action-state-group/evidencebook/pull/1423): fix(capsulectl): set up the presentation plugin in build-fixtures.sh
- [#1424](https://github.com/action-state-group/evidencebook/pull/1424): feat: read x-deal-v1 rules_input and replay a recorded rules check as an Evidence Result
- [#1425](https://github.com/action-state-group/evidencebook/pull/1425): feat(capsulectl): resolve a rules claim's evidence in deal rules-result
- [#1426](https://github.com/action-state-group/evidencebook/pull/1426): feat(capsulectl): keep what the rules checker read and add deal rules-result
- [#1428](https://github.com/action-state-group/evidencebook/pull/1428): feat(capsulectl): carry capsule-engine in the capsulectl release
- [#1430](https://github.com/action-state-group/evidencebook/pull/1430): chore(deps): bump capsule-engine to v0.9.0 and capsule-emit to v0.6.0 in capsulectl
- [#1432](https://github.com/action-state-group/evidencebook/pull/1432): ci: cancel superseded runs, cache the interop Rust builds, run the unrun deal page tests
- [#1433](https://github.com/action-state-group/evidencebook/pull/1433): ci: skip root jobs for design notes alone; overlap the Goose mailbox tests
- [#1439](https://github.com/action-state-group/evidencebook/pull/1439): test(ci): keep a failing git status from failing the listing cases
- [#1440](https://github.com/action-state-group/evidencebook/pull/1440): ci(release): wire capsule-evidencebook into the release flow
- [#1442](https://github.com/action-state-group/evidencebook/pull/1442): feat(capsulectl-book): record append rows writes many calendar rows in one call (#1438)
- [#1443](https://github.com/action-state-group/evidencebook/pull/1443): chore(capsulectl): require capsule-cli v0.1.7 and capsule-viewer/go v0.33.0
- [#1444](https://github.com/action-state-group/evidencebook/pull/1444): chore(deps): Bump the asg-libraries group across 1 directory with 5 updates
- [#1448](https://github.com/action-state-group/evidencebook/pull/1448): feat: move the company-side specs and vector sets from agent-action-capsule, with CI (agent-action-capsule#853)
- [#1449](https://github.com/action-state-group/evidencebook/pull/1449): ci(deps): check ASG Go module bumps in capsulectl and report daily
- [#1451](https://github.com/action-state-group/evidencebook/pull/1451): chore(deps): Bump github.com/action-state-group/agent-action-capsule/go from 0.26.1-0.20261203053514-44756b774920 to 0.27.0 in /capsulectl in the asg-libraries group
- [#1452](https://github.com/action-state-group/evidencebook/pull/1452): chore(deps): Bump github.com/action-state-group/capsule-viewer/go from 0.33.0 to 0.35.0 in /report in the capsule-viewer group across 1 directory
- [#1453](https://github.com/action-state-group/evidencebook/pull/1453): ci: point history_frame at this repository's documents in company-specs
- [#1454](https://github.com/action-state-group/evidencebook/pull/1454): fix(capsulectl): say every deal step kind in words in a shared report
- [#1458](https://github.com/action-state-group/evidencebook/pull/1458): fix(goose): no false payee-changed warning on a deal's pause cards
- [#1460](https://github.com/action-state-group/evidencebook/pull/1460): feat: take judge-record-family-v1 and its vectors from agent-action-capsule
- [#1461](https://github.com/action-state-group/evidencebook/pull/1461): fix: judge record family text, checker constraints and BSD licence text
- [#1464](https://github.com/action-state-group/evidencebook/pull/1464): chore(deps): Bump github.com/action-state-group/capsule-cli from 0.1.7 to 0.1.8 in /capsulectl in the capsule-cli group
- [#1466](https://github.com/action-state-group/evidencebook/pull/1466): fix(goose): the commitment carries its History card's checkpoint
- [#1468](https://github.com/action-state-group/evidencebook/pull/1468): fix(goose): close the by-hand run's pick, amount, refusal and Stop findings
- [#1471](https://github.com/action-state-group/evidencebook/pull/1471): feat(dealprofile): rule unattributed_pick and an optional matched_capsule_id
- [#1472](https://github.com/action-state-group/evidencebook/pull/1472): feat(capsulectl): deal check --picker-unknown, and accept matched_capsule_id
- [#1475](https://github.com/action-state-group/evidencebook/pull/1475): build(python): depend on PyPI releases only (#1437)
- [#1477](https://github.com/action-state-group/evidencebook/pull/1477): feat(release-set): carry the v0.1.8 release in set 1
- [#1478](https://github.com/action-state-group/evidencebook/pull/1478): chore(release): capsule-evidencebook 0.1.0 (#1437)
- [#1479](https://github.com/action-state-group/evidencebook/pull/1479): fix: open rows, out-of-order notice and placeholder websites; dispatch publishers by full tag ref
- [#1480](https://github.com/action-state-group/evidencebook/pull/1480): fix(capsulectl): one answer for who named an attribute, and name the matched earlier deal
- [#1484](https://github.com/action-state-group/evidencebook/pull/1484): refactor(capsulectl): call DecideCaseOwedBy for ruling checks
- [#1485](https://github.com/action-state-group/evidencebook/pull/1485): feat(release-set): a component mode for pins, and hold capsule-cli's modules at the cut
- [#1486](https://github.com/action-state-group/evidencebook/pull/1486): fix(capsulectl): say why deal admit refused a decision
- [#1488](https://github.com/action-state-group/evidencebook/pull/1488): fix(capsulectl): follow capsule-viewer go/v0.34.0 on the deal receipt page
- [#1489](https://github.com/action-state-group/evidencebook/pull/1489): feat(deal): give the reused-admission-output refusal a Code
- [#1490](https://github.com/action-state-group/evidencebook/pull/1490): fix(release-set): scan an ignored install file for moving references
- [#1492](https://github.com/action-state-group/evidencebook/pull/1492): chore(capsulectl): require capsule-cli v0.1.9
- [#1493](https://github.com/action-state-group/evidencebook/pull/1493): fix(capsulectl): card sentences, default limits and report waiting states
- [#1494](https://github.com/action-state-group/evidencebook/pull/1494): feat(release-set): pin set 1 and fail CI when a build falls behind it
- [#1496](https://github.com/action-state-group/evidencebook/pull/1496): fix(capsulectl): month-first dates in the not-asked reason and report row notes
- [#1499](https://github.com/action-state-group/evidencebook/pull/1499): fix(capsulectl): reword and disambiguate the card's terms line
- [#1500](https://github.com/action-state-group/evidencebook/pull/1500): chore(capsulectl): require capsule-cli v0.1.10 and capsule-viewer go/v0.35.0
- [#1501](https://github.com/action-state-group/evidencebook/pull/1501): docs(agents): correct stale statements in agent guidance
- [#1506](https://github.com/action-state-group/evidencebook/pull/1506): feat: take the personal-history Basic corpus, profile and generator from agent-action-capsule (#1502)
- [#1507](https://github.com/action-state-group/evidencebook/pull/1507): feat(capsulectl)!: remove deal compose --html and the deal view (#869)
- [#1509](https://github.com/action-state-group/evidencebook/pull/1509): docs(verifier): download the interop profile the Basic History profile pins
- [#1510](https://github.com/action-state-group/evidencebook/pull/1510): feat(release-set): set 2 on capsulectl v0.1.10, with the Collector component
- [#1511](https://github.com/action-state-group/evidencebook/pull/1511): fix(capsulectl): say "seller" in the new-merchant findings' shown words (#1447)
- [#1512](https://github.com/action-state-group/evidencebook/pull/1512): docs(spec): name ER -01 in the Basic History profile (#1508)
- [#1518](https://github.com/action-state-group/evidencebook/pull/1518): feat(capsulectl): let `book case publish --person` create a case book
- [#1521](https://github.com/action-state-group/evidencebook/pull/1521): fix(dealprofile): do not read digits in a sha256 digest as a phone number
- [#1522](https://github.com/action-state-group/evidencebook/pull/1522): feat(disclosure): add the disclosure pack profile v0, its schema and vectors
- [#1524](https://github.com/action-state-group/evidencebook/pull/1524): ci(deps): take ASG releases without cooldown and let manifest bumps pass
- [#1525](https://github.com/action-state-group/evidencebook/pull/1525): chore(deps): declare checkpointed-local-log by its package name
- [#1526](https://github.com/action-state-group/evidencebook/pull/1526): chore(deps): Bump the asg-libraries group across 1 directory with 3 updates
- [#1528](https://github.com/action-state-group/evidencebook/pull/1528): fix(capsulectl): close the case book gaps left after publish --person
- [#1532](https://github.com/action-state-group/evidencebook/pull/1532): feat: disclosure pack profile v0 in the facade, and follow the peers narrowing (#1138 PR 2)
- [#1534](https://github.com/action-state-group/evidencebook/pull/1534): chore(capsulectl): require capsule-cli v0.1.11
- [#1536](https://github.com/action-state-group/evidencebook/pull/1536): fix(capsulectl): name the recorded counterparty in the v1 deal list summary
- [#1538](https://github.com/action-state-group/evidencebook/pull/1538): docs: drop the Rust and Python port promises of #1138 PR 3 (#1535, #1537)
- [#1539](https://github.com/action-state-group/evidencebook/pull/1539): feat(release-set): set 3 on capsulectl v0.1.11
- [#1542](https://github.com/action-state-group/evidencebook/pull/1542): feat(capsulectl): add book report check-wording (#1541)
- [#1544](https://github.com/action-state-group/evidencebook/pull/1544): feat: hyphenated derivation field paths, and capsulectl follows the peers narrowing
- [#1545](https://github.com/action-state-group/evidencebook/pull/1545): fix(report): refuse a receipt with an unsigned or unchecked record
- [#1547](https://github.com/action-state-group/evidencebook/pull/1547): fix(goose): keep the deal id out of subject_ref on notes about a deal
- [#1548](https://github.com/action-state-group/evidencebook/pull/1548): docs(spec): the Basic History profile's correlation rule follows ER -01 section 3.1.1 (#1513)
- [#1550](https://github.com/action-state-group/evidencebook/pull/1550): feat: verify and trust ML-DSA records (x-deal-v1 pairs, capsulectl originals)
- [#1553](https://github.com/action-state-group/evidencebook/pull/1553): docs(spec): a strict invalid verdict is not Verified, except records not yet checkpointed
- [#1556](https://github.com/action-state-group/evidencebook/pull/1556): feat(deal): run an x-deal-v1 deal on a shelf with an ML-DSA record key
- [#1557](https://github.com/action-state-group/evidencebook/pull/1557): docs(design): drop the frozen Goose example from the disclosure pack writers
- [#1561](https://github.com/action-state-group/evidencebook/pull/1561): fix(spec): do not read an honest policy_declined as policy_mismatch
- [#1562](https://github.com/action-state-group/evidencebook/pull/1562): fix(pre-push): select steps by what changed since the last pass
- [#1563](https://github.com/action-state-group/evidencebook/pull/1563): feat!: ML-DSA counterparty halves, adjudicator refusal, and capsulectl-book's ML-DSA record key
- [#1566](https://github.com/action-state-group/evidencebook/pull/1566): feat!: pin the store that answers a correlation by either member and reads policy_declined only with proof (#1513, #1559)
- [#1567](https://github.com/action-state-group/evidencebook/pull/1567): feat(capsulectl): run a deal under an ML-DSA record key; draw unchecked checkpoints as incomplete (#1355, #1554)
- [#1570](https://github.com/action-state-group/evidencebook/pull/1570): feat!: take the corrected policy check, and a batch of capsulectl, report and deal skill fixes
- [#1580](https://github.com/action-state-group/evidencebook/pull/1580): fix: refuse the words that caused a pause as its approval; section 6 shown-log exception (#1572, #1574)
- [#1581](https://github.com/action-state-group/evidencebook/pull/1581): feat(dealprofile): an intent states a pick made in only an item's name by option place or commitment (#1573, root half)
- [#1584](https://github.com/action-state-group/evidencebook/pull/1584): test: run go/personalhistory over the Basic corpus here (#1583)
- [#1585](https://github.com/action-state-group/evidencebook/pull/1585): feat(capsulectl): record a pick made in only an item's name by option place or commitment (#1573)
- [#1586](https://github.com/action-state-group/evidencebook/pull/1586): feat(dealprofile): an approval can seal the labels the host showed for the card's options (#1569, root half)
- [#1587](https://github.com/action-state-group/evidencebook/pull/1587): feat(capsulectl): a copy for someone else warns that the item name goes into it (#1571)
- [#1588](https://github.com/action-state-group/evidencebook/pull/1588): feat(capsulectl): an approval seals the labels the host showed for the card's options (#1569)
- [#1593](https://github.com/action-state-group/evidencebook/pull/1593): feat(deal): a journal view that reports which of a deal's steps it lacks (#1582)
- [#1596](https://github.com/action-state-group/evidencebook/pull/1596): feat(capsulectl): deal respond answers standard_history/5; the v1 report says what you chose
- [#1601](https://github.com/action-state-group/evidencebook/pull/1601): fix(deal): clear a step's pending payload by its place, not its record digest (#1597)

A minor version: x-deal-v0 approvals and intents gain members that a checker before this version refuses
(#1569, #1573), and other changes break existing behavior: see the sections marked **(breaking)** and the
pull requests whose title carries `!`. Update verifiers before producers.

### API: the journal view (#1582)

- `deal.Store.DealJournalView`, `deal.JournalView` and `xdealv1.CouldNotCheckError` are new and exported
  in this version; no change to their shapes is planned.

### Changed

- `capsulectl deal check`: the shown words of the Everyday Rules' new-merchant findings (r02, r06) say "seller" (`rules.findings[].words`, a deal pack's card lines, a payment's recheck refusal and `deal report`'s lines). The sealed finding keeps the rules checker's words.

### Added (x-deal-v0): an approval can seal the labels the host showed for the card's options

The approval body takes an optional `shown_options`, the labels the host showed for the card's one-tap options by option id (`hold`, `verify_contact`, `proceed`), so the record of an approval says what the person saw ("Buy anyway", "Don't buy") beside the card's own option id, whose meaning stays the card's. Never on a `confirm_limits` answer. A checker that predates the member refuses a record that carries it, so a verifier takes this change before a producer writes it. ([#1569](https://github.com/action-state-group/evidencebook/issues/1569))

### Added (x-deal-v0): an intent can state a pick made in only an item's name by place or commitment

The intent body takes `asked_option` (the place, from 1, of the option in the latest options step) or `asked_item_commitment` (a commitment to the name where no shown option names it) in place of `asked.item`, for a user who said only the item's name, which is their committed words. An intent that states the item this way carries its move, and a place is one the latest options step shows; the opening intent of a deal or a sale carries no place. The Go, Rust and Python checkers (the chain stage, the v1 journal walk and the typed body) read either as naming the item, so an earlier check no longer covers a step after it and the agent's delegation of the item ends, as with `asked.item`. A checker that predates these members refuses a record that carries them (the body is closed), so a verifier takes this change before a producer writes them. A commitment hides the name only from a reader without its opening: `terms.item` states it in the clear on later records. ([#1573](https://github.com/action-state-group/evidencebook/issues/1573))

### Changed: agent-action-capsule go v0.25.0, so the Result gate admits `subject_bundle` (#1092)

- The root module, `capsulectl/` and `report/` require `github.com/action-state-group/agent-action-capsule/go` v0.25.0 (was v0.24.0). Its Evidence Result v0 gate admits the optional claim member `subject_bundle` (agent-action-capsule#674, spec/evidence-result-v0.md section 4.5), so `ReportFromDerivation` and `ReportFromWindows` seal an evaluator's Result whose claims name the Evidence Bundle that shows their subject, and still refuse a malformed one. The version also carries composed signature profiles and strict Ed25519 verification (agent-action-capsule#678, #703).

### Added: the adjudicator gathers four books (#861)

- **The full adjudicator copy.** `ReportCopy.Full` makes `StatusProvider.ReportWithBook` add the whole deal book (`records`) and the copy of the other side's book the party holds (`received`) to an adjudicator's copy. `VerifyFullCopy` checks it, and `VerifyReportBundle` applies the same checks to any copy that carries `records`. An adjudicator's request names it with the derivation `deal_adjudicator_copy/1` (`DerivationAdjudicatorCopy`).
- **One book's facts.** `Cadence.BookEvidence` hands over one book's facts with their stamp proofs, link openings and receipts, and no status opening. `VerifyBookEvidence` checks them and returns the record times they give, never earlier than the shelf's own. `HandoverTimes` also times a received record (`ReceivedRecordTime`), and `StampProofRecomputes` checks a stamp proof against a book's record ids.
- **Gathering a case.** `GatherCase` reads a dispute, the case-opening copies and up to two full answers into one case. Each side is read from its own book and from the copy the other side held. Where the two differ, the copy the other side held governs, and both are kept. No branch is read past a fork the held copy does not reach. Each record says what timed it (`CaseRecordTimes`).
- **The ruling's `sources`.** A ruling from a gathered case names, per side, the last record read from each source, or null for a source not shown, and the position of any fork. It is an OPTIONAL member, so a reader from before it refuses such a ruling. `SealRuling` refuses a gathered ruling against a side of which the case shows no record (none read, no source shown, no fork kept as evidence).
- **Fixed.** `SealRuling` now seals a ruling whose remedy has an amount. Before, it failed to canonicalize the number.

### Fixed: `deal audit-host` reads x-deal-v1 deals (#758)

- **The bug.** `deal audit-host`, the daily check of host actions, read deals only through the x-deal-v0 path. So every consequential action on an x-deal-v1 deal was listed as `unrecorded`, even when the deal held it.
- **The fix.** It now also reads each x-deal-v1 deal's own records, as stored and writing nothing. A payment from `deal settle --sent` on covers the host's pay record, matched by deal id, or by amount, currency, merchant and time, exactly as on x-deal-v0. A payment or refund whose send failed covers nothing, and neither does a refund received, which is the other side's act. Each deal in a store holding both versions covers its own actions.

### Changed: `book report coverage` prints each placed deal's line and the report's limit (#797)

- On a report over a deal store's windows, `book report coverage` names a deal placed in a window with no answer, or answered at a tree the chain does not prove, and prints each covered deal's line under `deals`: its answer covers its whole book, records after its window included. `limits` now ends with the report's limit (each answer proves its rows are in the holder's log; the rows' field values are the holder's word; no proof shows that no row was left out), in place of the line "No check shows that an answer holds every row of its window."

### Changed: `book report build` pages name the command that re-checks them (#1144)

- The plain bundle page and the contract page `capsulectl book report build` writes show `capsulectl verify --bundle <file>` in "For checkers", with the file's own name (quoted when the shell would read it), so a checker who opens the page sees the command that re-checks that file (capsule-viewer#532).

### Added: `BundleRequest.DisclosureRecordedElsewhere` (#626)

- A bundle built with `DisclosureRecordedElsewhere` (with `At`, a checkpoint the book already has) leaves the book unchanged: no disclosure record and no new checkpoint.
- It is for a host that records the disclosure outside the book, as an x-deal-v1 deal book must, since a disclosure record in it is not an x-deal-v1 record and every later report of the book would refuse it.
- Without `At` it is refused.

### Added: Bundle.DisclosureEntry, the disclosure record a host records elsewhere (#807)

- `Bundle.DisclosureEntry`: a bundle built with `DisclosureRecordedElsewhere` now hands back the disclosure record the book would have appended (naming the bundle's digest and anchor, citing every disclosed record; those records and the anchor are the source book's), so a host records the hand-over where it keeps it, such as the current window's book for a bundle of an earlier window in its grace (evidencebook#807).

### Changed: a bundle over the reader limit is refused with a named hint (#1216)

- `capsulectl disclose`, `bundle` and `permalink` on a jsonl profile refuse any bundle over the size every reader verifies (evidencebook's `MaxBundleBytes`, 64 MiB since #1224), not only a Result over case books, with the bundle's size, the limit and what narrows it (`--attach-input-originals`, `--payloads all`, `--closure-depth`, a narrower root), instead of a bare limit error that capsule-cli printed as its generic suppressed text. No file is written.

### Changed: an Evidence Bundle has its own size limit, 64 MiB; a reply stays at 8 MiB (#1224)

- `MaxBundleBytes` (64 MiB) bounds the bundle `VerifyBundle` reads, in place of `MaxReplyBytes` (8 MiB), which keeps bounding a peer's reply and a record's originals. A report bundle is written into an offline page, not stored as one record, so it is not held to the artifact store's 8 MiB; a bundle held whole in one record (`held_bundle`, `case_bundle`) still is, and a `Close` that would hold a peer bundle over 8 MiB is refused naming `limit: held bundle bytes`. Measured on the EU AI Act obligations pack over tau2 airline case books (headers only, mock judge): about 0.19 MiB per case, so one bundle holds about 340 cases; a page of 37 MiB (200 cases) verified in about 1.1 seconds in headless Chrome and `verify --bundle` read it in 0.7 seconds with 0.4 GB resident.
- `MaxBundleValues` (5,000,000 arrays, objects and commas outside strings) is checked by a scan before a bundle is decoded: a 64 MiB bundle of empty objects or scalars would otherwise decode to several GB (measured about 90 times its size for objects at 8 MiB), and a real bundle holds about 6,000 per MiB.
- `Page.Permalink` refuses a link longer than the viewer plans for (1 MiB) naming its size and pointing to the offline page, which holds the same bundle.

### Changed: a bundle over the limit says "too many cases" and how many fit (#1224)

- `capsulectl book case set seal` and `disclose` of a Result over case books name the count, the average size per case and about how many cases fit the bundle limit, in place of a bare size. `book report coverage --bundle` reads a bundle file with the bundle reader's bound (capsule-cli's `MaxBundleInput`), not the 12 MiB of an input file. To fit a larger shelf, narrow the set: a period (evidencebook#1219) or `--cases person=<id>`, and `--payloads none`.

The deal cadence store is pruned on its own write path. A tick before the format switch kept a copy of each live log's checkpoint statement in that log's leaf in every tick, so a shelf grew by one statement per live deal per tick (30 live deals, 288 ticks a day: 11.07 MB a day with Ed25519 checkpoints, about 72 MB a day with ML-DSA-65-sized ones). Now, when a receipt names a newer tick for a checkpoint, the older ticks' copies are removed in the same transaction (the tree root, the stored checkpoints and the receipts do not change, and the tick a chain proof or a handover reads keeps its copy), and a file written before this change is drained 64 ticks per tick, stamp and receipt. Stamps are never pruned. New `Shelf.PruningInEffect` reports, from a `shelf_prune` marker in the shelf file, whether the file is pruned by the current rule; a host that makes checkpoints larger checks it first. An older build of any of the three implementations that reopens the file can write the copies again; `PruningInEffect` reports false as soon as a finished tick above the newest one this build wrote is in the file, and this build counts such ticks as backlog on its next write or receipt, so larger checkpoints stay gated until they are drained. A receipt another implementation adds for a tick that already exists can leave a copy this build keeps, one per checkpoint that receipt names; it loses no evidence and is not detected. A failed removal never fails a tick or a receipt, and a receipt after a long run of ticks walks back at most 256 older ticks at once: the backlog pass goes back and finishes the rest. A log that leaves the live set and returns with the same checkpoint and no new record, before any receipt named that checkpoint, can leave the copies from before its absence; they take space only, no proof reads them.

### Added: `Cadence.Receipts` (#788)

- `Cadence.Receipts` gives the witness receipts a shelf holds for one of its signed cadence checkpoints. A party sends them beside its stamp proof; x-deal-v1's entry check reads them to see that a witness registered the party's checkpoint. A receipt carries no record content: only the witness's URL, its signed receipt, and the entry hash with its position in the witness's log (leaf index and tree size).

- **`capsulectl/go.mod` requires capsule-cli v0.1.7 and capsule-viewer/go v0.33.0, and `report/go.mod` requires capsule-viewer/go v0.33.0.** The report pages the book writes are drawn by capsule-viewer 0.33.0 (a window height change no longer refuses a case-set report, capsule-viewer#1158). capsule-cli v0.1.7 itself requires capsule-emit/go and checkpointed-local-log/go at pseudo-versions (capsule-emit v0.6.1-0.20261208130320-436481442c37, checkpointed-local-log v0.4.1-0.20261208130915-57c1bd1d26ab), so `capsulectl/go.mod` resolves those too.
- **The pages the book and the deal plugin draw read differently with viewer 0.33.0.** Core pages (capsule-viewer#1151) and the v0 receipts (#1160) end on the shared Technical details section. On a core page the title reads "✓ n passed · k failed · j not checked" in place of "N of M checks passed" and the scope note reads "These checks cover…" in place of "The ten checks cover…"; on both, the "For checkers" heading and the "Records in this bundle: N records" heading are gone (the section's own line says "N records."), and "About this file" prints the bundle's producer key (the one place a key or hash of the file is printed, #693). The committed pages under `report/testdata/presentation` and the pages and snapshots under `capsulectl/testdata/presentation` are redrawn, and the checks that assert this text follow.

### Changed: capsulectl requires agent-action-capsule go v0.27.0 and capsule-cli v0.1.8 (#1451, #1464)

- `capsulectl/` requires `github.com/action-state-group/agent-action-capsule/go` v0.27.0 (was the pseudo-version `44756b774920`, which v0.27.0 contains), the first Go tag that holds that gate commit. `capsulectl/` also requires capsule-cli v0.1.8 (was v0.1.7, which the capsulectl 0.1.7 pins entry in this release names; this supersedes it), the published core built on that same version (capsule-cli#782), so core and plugins carry one gate version (#1464). The book plugin's tests give the same results on both gate versions, and again with capsule-cli v0.1.8 (609 PASS lines, 0 failures).

### Added: `capsulectl-book book acknowledge` and `book rebut` answer the counterparty's Close (#116)

- `book acknowledge` records that this book has seen the counterparty's Close for a period and agrees (an `acknowledgement` record, `acknowledges` link), which makes it AGREED; `book rebut --reason TEXT` records that it disputes it (a `rebuttal` record, `rebuts` link, statement `{"reason": TEXT}`), which makes it CONTESTED. The Close is the one `book close` would cite from the `--peer` bundle under the pinned key; its head need not be disclosed. The record goes in the current book (the current window on a windowed store) under a checkpoint. A repeat returns the first record from any window; acknowledging after a rebuttal of the same Close, and a second rebuttal with another reason, are refused. Neither checks the exchanges or holds the bundle: an acknowledgement is the person's statement, and the skill runs either only on their word.
- `book close --peer` against a counterparty's Close now holds the peer bundle it relies on (#1009) and prints it as `held_bundle`, on a repeat too; on a windowed store it seals in a window's grace again. `capsulectl/go.mod` requires the evidencebook commit with the grace fix.

### Fixed: capsulectl-book's History card page draws `standard_history/3` and `/4` cards (#1075)

- capsulectl-book ships the History card module of capsule-viewer go/v0.28.0 (it shipped go/v0.18.3's). The old module read only `standard_history/1` and called every `/3` and `/4` card unreadable, though `/3` is `deal standard-history card`'s default. The module's files in `standard-history-VERSION.tar.gz` and their digests in the handshake change; unpack the new archive beside `capsulectl-book`.

### Added: `book report build --receipts` takes `{"exchange_capsule_id", "not_closed": true}` for a deal that had not closed when the page was built ([#778](https://github.com/action-state-group/evidencebook/issues/778))

- A deal that had not closed (an invoiced exchange with no settlement or delivery recorded yet) has no receipt, and `held` would say its holder chose to keep one off the page. `not_closed` says the deal had not closed when the page was built; capsule-viewer draws "No receipt: this deal had not closed when this page was built." (capsule-viewer#358). Exactly one of `receipt`, `held` and `not_closed` per entry; a deal with no entry still reads "Receipt not carried with this page" (a page built wrong).
- `capsulectl/go.mod` requires `report` v0.6.0, the release with `Receipt.NotClosed` (evidencebook#784) and capsule-viewer go v0.23.0, whose page runtime draws the line.

### Added: `capsulectl-book book report build --receipts` carries deal receipts into a settlement report (#764)

- `book report build --receipts FILE` takes a JSON list of `{"exchange_capsule_id", "receipt": <the bundle the node served>}` or `{"exchange_capsule_id", "held": true}` (the holder's share policy keeps it off the page) and puts the deal view, the module that opens a deal's receipt, in the page with each receipt, so capsule-viewer's deal-line "Open receipt" control (capsule-viewer#351) has a receipt to open. `report.Build` maps each entry to the one deal whose claims cite its exchange capsule (the part of a claim id before `::`); a deal with no entry reads "Receipt not carried with this page", an id no deal cites is ignored and listed as `ignored_receipts` in the build output, and one the claims of two deals cite is refused, as is a bundle the deal view does not draw. That a bundle is the receipt of its capsule's deal is the caller's word until agent-action-capsule#674 and capsule-viewer#353. Nothing is carried without the flag, which cannot be used with `--permalink` or `--diagnostic`; a composed receipt is not carried yet.
- `capsulectl/go.mod` requires `report` v0.5.0, the release with `View.Receipts` and `Page.IgnoredReceipts` (evidencebook#768, #769), which also brings the x-deal-v1 refusal `book report build` lacked ([#767](https://github.com/action-state-group/evidencebook/issues/767)): an x-deal-v1 bundle is refused with the pointer to its v1 deal report, and a test holds it. capsule-viewer go v0.22.0 refreshes the page runtime.
- The deal view's files and module builder moved to `capsulectl/internal/deal/assets`, which `capsulectl-deal` and `capsulectl-book` both link; neither launcher links the other's commands or hooks, and the launcher boundary test now says so by exact package.

### Added: `capsulectl-book book respond` tells the holder's operator the reason the gate decided on (#580)

- Under the uniform refusal policy a refused request is sent `policy_declined` in place of a reason that would disclose what the policy protects (#473). When the two differ, `book respond` now prints one local diagnostic line on stderr naming the request digest, the reason sent and the reason decided, through `RespondOptions.OnRefusal` (#582). The decided reason is never in the reply, the refusal record, the book or the command's JSON result; a test holds each of those.

### Changed: `capsulectl book report build --receipts` opens receipts with capsule-viewer's receipt modules (#869)

- capsulectl-book requires report v0.9.0. A settlement report built with `--receipts` carries capsule-viewer's receipt modules (`capsuleviewer.receipt.unilateral/v0` and `.seller/v0`, from capsule-viewer's Go package `receipt`, capsule-viewer#383) instead of evidencebook's deal view. A receipt there reads as a shared copy, with the verifier's top line.
- A Mesh node's receipt can now be carried. It is a producer selection, which `capsulectl deal verify --bundle` calls INCOMPLETE because its interval coverage is withheld as `selection_not_checkable`. Each carried receipt's check admits that INCOMPLETE, and no other: every other claim must pass and the deal section must be read and pass. The report admits it on the page's own verdict (report v0.9.0). Before, every Mesh receipt was refused.
- capsulectl and report require capsule-viewer go v0.27.2. A receipt's top line says "Checked in this browser by …" when the page's own check ran, and the buyer's receipt shows no Amount card when no signed field carries an amount (capsule-viewer#391). A browser without Ed25519 draws no receipt, only the can't-check line (#392). The page checks a capsulectl-deal copy's standalone report itself, so those receipts draw, and says so ("This page checked it itself: …"); a copy whose report fails reads as not verified (capsule-viewer#398, #410). An x-deal-v1 copy, whose report a page can't yet check, draws only a line saying so and how to check it (capsule-viewer#405). The committed report pages, capsulectl's copies of them and their snapshots change in the viewer's version, commit and embedded runtime.

### Added: capsulectl-book keeps one book per source case, with the person it is about (#1209)

- `book backfill run --case-books` places each source case (a support ticket) in its own book on the profile's case shelf, `book/cases.db`, beside the profile's own store, which it leaves untouched. A case book begins with a `subject_root` of kind `case`; when the source names the person the case is about, that root commits it as the field `counterparty_ref` (a salted commitment; the id stays in the holder's artifact store, so a copy for anyone else carries only the commitment). Each case book has its own `backfill-import/v0` record (its rows, its window, the gaps declared for its sources) and its own Tier B Capsules; the pass's source-wide record, which carries the watermark across cases, goes to the shelf's pass book. A case's person is fixed once written, and a row stays in the case that first digested it.
- backfill-source-record/v0 gains a `case` line (`case` with exactly one of `person` and `no_person`) and a row's `case`; a file with either needs `--case-books`, and one without is read as before (`capsulectl/BACKFILL.md`). A case id is in clear in every copy, so a case line whose `case` contains its `person` is refused. The `case` line is not yet in AAC text and may change before it is specified (#1212).
- `book case list [--person ID]` lists the case books, or one person's, from the holder's own openings; `book case publish --case ID` and `book case checkpoint --case ID [--publish]` seal into and checkpoint one case book, which keeps its own witness state.
- Every verb that acts on one book (`result build`, `report build --seal`, `report check`, `close`, `reconcile`, `request`, `respond`, `backfill status`, `policy`, `card register`, `holder-page`, and the core's `bundle` and `disclose`) takes `--case ID` to act on that case's book. `backfill status --case-books` reads the pass book. One Result over many case books is #1210.

`capsulectl-book result build` and `book report build` over a case set now use the report module that states a case set as imported beside the holder's own records and hands the viewer the first-source day of each case that has a timed source record (evidencebook#1227, 3 of 3). A test builds a Result over backfilled cases that also hold a judgment and reads the Imported stamp, its banner and `caseDays` on the page.

### Added: `book case set seal --from/--to` seals the case books of one UTC period (#1219, 2 of 2)

- `capsulectl book case set seal --from YYYY-MM-DD --to YYYY-MM-DD` keeps the case books whose first source row (the earliest row time its import records carry, not when it was imported) is on those UTC days, both included, so each case is in exactly one of any run of consecutive periods. It composes with `--cases person=<id>`. The sealed `case_set` records the period, `result build` and `report build` check and state it, a repeat of the same period reuses the set, and an empty period, a half-given or unreadable period, and a case with no timed row are refused before anything is sealed.

### Added: one Result and one bundle over many case books: `book case set seal` (#1210)

- `capsulectl book case set seal [--cases all|person=<id>] [--payloads none|selected] [--out FILE]` bundles every record of each case book of the profile's case shelf (or of the ones whose source names that person), at a checkpoint covering it. In the profile's own book it seals one `case_bundle` record per case, whose payload is that bundle, and one `case_set` record listing them, then prints each case's record for the evaluator. `--payloads none` (the default) carries every record's Capsule and header and withholds every record's payload by digest: the judge reports and the conversation text alike. A person's set commits the person, never in clear text. A repeat over unchanged books seals nothing new; a bundle of the other payloads mode is never reused. A set whose case bundles alone would exceed the 64 MiB every reader verifies (`MaxBundleBytes`, #1224) is refused before anything is sealed.
- `book result build` checks a Result that cites a case set before sealing it: exactly one set, every case cited, every record of each case book carried under the holder's key, nothing outside the set, and a `coverage_report` that reads backfill-only exactly when every case's published Capsules were imported. A citation of a case book's own record is refused with the `case_bundle` record to cite instead.
- `book report build --holder-checkpoint-key` states a report over case books in a banner: the case count, each case's line, and that the conversation text is not in this copy when it is withheld. `book report coverage` prints each case's line. A Result over case books whose bundle would exceed the limit is refused by `disclose`/`bundle`, with the narrower set to seal.

### Changed: capsulectl checks a Result with capsule-cli's CheckRecords gate (capsule-cli#473)

- `capsulectl-book result build` and `capsulectl-deal deal terms-result` check a Result with capsule-cli's `cli.CheckResult`, which runs agent-action-capsule's `evidenceresult.CheckRecords`. The plugins no longer vendor the Result schema or its vectors' pin. A Result with a close or calibration claim is checked against the records it cites, which `result build` supplies from the book (each record as a bundle over the book discloses it: a published capsule's `agent_input`, any other record's header), once the book is open; every other Result is still checked before the book is opened.
- The gate's refusal messages are the core's, so a few differ from earlier releases: a close state that the counterparty's links do not support reads "close_state is asserted X but the cited Close's counterparty links read Y", and the schema errors name the failing location.
- Behavior change: `result build` now refuses a calibration claim whose judge records (calibration-summary/v1, human-rating/v1) were sealed as a record statement, with the gate's message ("a record of kind <nil>; a calibration claim cites only calibration-summary/v1 and human-rating/v1 records" or "cites 0 calibration-summary/v1 record(s)"). The gate reads `record_version` at the top level of what a bundle discloses of a record, and a book record's header has none (it sits under `statement`); `report build` already refused such a Result, so this moves the refusal to the build ([agent-action-capsule#751](https://github.com/action-state-group/agent-action-capsule/issues/751) asks the spec whether the statement form should count). A calibration claim over judge records that are published Capsules still builds: the gate reads each record's payload as a bundle discloses it, the capsule's `agent_input` when the book retains it. Close claims are unaffected.
- `capsulectl-book result open` checks only the schema of a Result with a close or calibration claim; the rules over the records those claims cite are checked by `result build`, against the book.
- `capsulectl` requires capsule-cli at its merged main (c8cbbdb) and `evidencebook/report` at its CheckRecords release (83cecad).

### Changed: `capsulectl-deal` moves into this repository (#610)

- The `capsulectl-deal` plugin (`capsulectl deal ...`: the deal verbs and a deal profile's SQLite store) moved here from evidencebook-deal with its commit history, to `capsulectl/cmd/capsulectl-deal`, `capsulectl/internal/deal`, `capsulectl/skills/deal` and `capsulectl/examples`. `capsulectl/` is now one module with two launchers, `capsulectl-book` and `capsulectl-deal`, built from one source tree, tested by one CI workflow (eight race shards and two plain shards of `capsulectl/scripts/test.sh`, the deal pages, portability, studio replay and presentation pass jobs, and the nightly full-case race run) and released together: one `capsulectl/vX.Y.Z` tag publishes both launchers, `deal-view-` and `deal-skill-` archives, and one `SHA256SUMS`, with the asset names evidencebook-deal used. Neither launcher links the other's package, so each keeps its own commands, hooks and wording, and `capsulectl` stays core-only. The deal changelog up to the move is `capsulectl/CHANGELOG-deal.md`; its issue and PR numbers are evidencebook-deal's.
- `capsulectl/go.mod` requires capsule-cli `v0.1.0-rc46` (was rc45): the first release that hands `SetDealV1ReportVerifier` the x-deal-v1 extension. The core-only `capsulectl verify` still reports the x-deal-v1 report rule `NOT_CHECKED`; `capsulectl-deal verify --bundle` runs it.
- A deal release's notes link is now this repository's `capsulectl/vX.Y.Z` release, and the release workflow refuses a version a shared copy's producer string cannot carry.

### Changed: `capsulectl book doctor --probe` asks `history_card/2` (evidencebook#1011)

- `--probe` asks checkpoints, then `history_card/2`, and verifies both; it no longer asks `history_card/1`, which is retired as an asked form. The node still answers `history_card/1` to anyone who asks it. The `probe_history_card` finding keeps its name and says which form it asked. The command repins the evidencebook library at 34dffa10, which carries the change (#1016).

- **`capsulectl/go.mod` pins capsule-engine v0.9.0 and capsule-emit v0.6.0.** The capsule-engine command
  pin is a tagged release.

### Docs: installing a capsulectl-book and capsulectl-deal release (#895)

- capsulectl/README.md gains "Install a release": the one `capsulectl/$V` release at the core's version, which core pre-releases have none, the downloads, the checksum and attestation checks, the two archives unpacked beside the launchers, and `capsulectl plugin install`.

### Changed: one capsulectl release carries the core and both plugins (#895)

- A `capsulectl/vX` release is now the one capsulectl release a person installs. It carries the core `capsulectl-vX-{os-arch}`, which is capsule-cli's published build of that version carried unchanged, together with the `capsulectl-book` and `capsulectl-deal` launchers and their archives. It has one version and one `SHA256SUMS`. The launchers stay plugins that the core installs.
- `capsulectl/scripts/release-core-assets.sh` adds the core. It checks the core against its release's `SHA256SUMS` and its attestation, bound to capsule-cli's release workflow, the tag and the commit `go.mod` resolves. It then runs the core and installs both launchers with it. The release workflow runs the script after the plugins' attestation, and the `capsulectl` CI dry run runs it against the core `go.mod` requires.
- The release notes, `capsulectl/README.md` "Install a release" and `capsulectl/RELEASING.md` give one download set and two provenance checks: the core with `capsulectl-vX.sigstore.json` from capsule-cli, and the plugins with `capsulectl-book-vX.sigstore.json` from this repository. Releases made before this change carry no core.

### Changed: capsulectl's book and deal skills are one agent skill on five verbs (#995)

- `capsulectl/skills/capsulectl-book` merged into `capsulectl/skills/deal`, which keeps its name and path, so `deal open --skill`, the install check and the `deal-skill-$V.tar.gz` release asset are unchanged; the asset now carries the book commands too. The skill teaches five verbs, check, record, ask, verify and show, in one table, "The five verbs", that maps each to an existing `deal`, `book` or core command; book commands run on a book profile, never the deal profile. No command changes.
- The commands outside the five are expert commands, kept with their instructions in the skill's references: `references/setup.md` (installing the plugin, creating the profile and store, moving a store to x-deal-v1, the materiality predicate, the checkpoint cadence and its network grant), `references/expert.md` (reading at the last checkpoint with `deal tick`, `deal settlement`, the window commands, `deal set-version`, the daily check of host actions with `deal audit-host`) and `references/book.md` (the book commands in full, with `book close`, `book result derived-inputs` and the window commands as expert commands). SKILL.md keeps the rule that setting up is the user's step, and names the setup reference as required reading before the first deal on a profile.
- The skill names Mesh's service card as an exception, not a second commerce card. The book skill's `AGENTS.md` copy is gone; `skills/deal/scripts/check-book-verbs.sh` and `run-book-demo.sh` replace its `check-skill.sh` and `run-scripted-demo.sh`.

### Changed: `capsulectl` requires the evidencebook library at cc061f0e (#895)

- `capsulectl/go.mod` requires the `evidencebook` library at cc061f0e (was 7ad15a2d), the main of 2026-11-25. Both launchers are then built against the x-deal-v1 receive role check (#887) and the front door's calls (#908). The old pin already carried the `deal` package (#911). The capsule-cli requirement is unchanged: it stays at main 0043a944, which carries v0.1.0-rc54 and `cli.StapleVerdict` (capsule-cli#638).

### Changed: `capsulectl` pins capsule-cli v0.1.0-rc52, and a wording pack that lacks keys is pinned with a notice (capsule-cli#627)

- `capsulectl/go.mod` requires capsule-cli `v0.1.0-rc52` (was rc51). `profile update --wording` no longer refuses a pack that lacks keys of the core's or of a plugin's built-in pack (an older plugin on a newer core): it pins the pack, prints a `wording_notice`, and the whole built-in pack is used until the pack is updated; `doctor --install-check` adds a `warnings` entry. A pack whose `card.terms.*` entries could hide a term is still refused (evidencebook#834).

### Changed: `capsulectl` pins capsule-cli v0.1.0-rc53 and report v0.8.0 (evidencebook-skills#248)

- `capsulectl/go.mod` requires capsule-cli `v0.1.0-rc53` (was rc52; capsule-viewer/go v0.23.1, so `presentation build` draws an `eu-ai-act-obligations-report/v2` report, capsule-cli#630) and `report` `v0.8.0` (was v0.7.0). The report module's own changes since v0.7.0 are the coverage banner that names each placed deal (#848), `capsulectl-deal` emitting `parent-log-witness/v1` (#826) and the rc50 pins (#816); the last two already shipped in capsulectl rc52. New in `capsulectl/v0.1.0-rc53` since rc52: the window-split deal store (#847), the buyer's confirmed task authority (#841) and `book window convert` (#837).
- `capsulectl/go.mod` also requires the `evidencebook` library at 8ddb2abe (was 3550482e), which carries a placed deal's coverage line and findings naming the deal book once (#849).

### Changed: capsulectl moves to capsule-cli v0.1.0-rc49, capsule-viewer go v0.22.0 and the library at ae9169d4; report to capsule-cli rc49 (#765)

- `capsulectl/go.mod` requires capsule-cli v0.1.0-rc49 (the release capsulectl/v0.1.0-rc49 pairs with), capsule-viewer go v0.22.0 (the receipts viewer `report/go.mod` took in #768) and the evidencebook library at ae9169d4. capsulectl rc49 ships the Terms Pack verbs of #754 (`book result derived-inputs`, `book report derive`, packs in `book/derivations`), which live in capsulectl's own module; the library bump brings the x-deal-v1 refund-leg payment check fix (#757), the derivation proofs test vectors (#756) and the receipts carried into a settlement report (#764).
- `report/go.mod` moves to capsule-cli rc49. capsulectl's copies of the two pages `book report build` writes (`capsulectl/testdata/presentation/4-monthly-outcome` and `5-monthly-compliance`: `page.html`, `snapshot.json`, `build-snapshot.json`) follow the report module's pages, which the presentation pass reads (it holds the viewer's version text).

### Released: capsulectl-book and capsulectl-deal `capsulectl/v0.1.0-rc50` (#802)

This release pairs with capsule-cli `v0.1.0-rc50` (`capsulectl/go.mod` requires it, with `report` v0.7.0 and capsule-viewer go v0.23.0; `report/go.mod` moves to capsule-cli rc50 too) and is cut from main at f31db8ca. capsule-cli rc50 removed the deal-format verify code from its core, so this is the first capsulectl built on it: capsulectl-deal carries its own copies (#809). x-deal-v1 is the default deal version (#749).

Every pull request merged since `capsulectl/v0.1.0-rc49` that changes capsulectl, `report` or the deal skill:

- [#749](https://github.com/action-state-group/evidencebook/pull/749): feat(deal): x-deal-v1 is the default deal version (#626)
- [#759](https://github.com/action-state-group/evidencebook/pull/759): feat(deal): the deal skill teaches x-deal-v1; the x-deal-v0 procedures move to a legacy file (#626)
- [#760](https://github.com/action-state-group/evidencebook/pull/760): fix(deal): deal audit-host reads x-deal-v1 deals (#758)
- [#766](https://github.com/action-state-group/evidencebook/pull/766): feat(deal): agree to your own x-deal-v1 offer with a party that keeps no records (#762)
- [#770](https://github.com/action-state-group/evidencebook/pull/770): feat(capsulectl): book report build --receipts carries deal receipts into a settlement report (#764, #767)
- [#772](https://github.com/action-state-group/evidencebook/pull/772): feat(deal): a card checkout's payment on x-deal-v1, under the merchant's order number (#771)
- [#776](https://github.com/action-state-group/evidencebook/pull/776): test(deal): the receipt page check takes the deal-format verdicts from the plugin (#735)
- [#784](https://github.com/action-state-group/evidencebook/pull/784): feat(report): Receipt.NotClosed marks a deal that had not closed when the page was built (#778)
- [#786](https://github.com/action-state-group/evidencebook/pull/786): feat(capsulectl): book report build --receipts takes not_closed (#778)
- [#792](https://github.com/action-state-group/evidencebook/pull/792): fix(deal): on x-deal-v1, an answer that was not applied authorizes nothing (#790)
- [#796](https://github.com/action-state-group/evidencebook/pull/796): feat(deal): deal ruling, the adjudicator's verb, and deal dispute --challenge (#773)
- [#801](https://github.com/action-state-group/evidencebook/pull/801): feat(deal): deal ruling entries, deal receive of a copy, and share gate fixes (#773, #787)
- [#806](https://github.com/action-state-group/evidencebook/pull/806): feat(report): View.Coverage states the range a report over time windows covers (#689)
- [#809](https://github.com/action-state-group/evidencebook/pull/809): feat(deal): capsulectl-deal reads its own deal formats on capsule-cli rc50 (#735)
- [#810](https://github.com/action-state-group/evidencebook/pull/810): feat(deal): deal checkpoint proof, a deal book's stamp proof with its witness receipts (#788)
- [#813](https://github.com/action-state-group/evidencebook/pull/813): feat(report): Receipts.Gate, the caller's own check of each carried receipt (#735)

### Changed: capsulectl and report move to capsule-cli v0.1.0-rc48 and capsule-viewer go v0.20.0 (#739)

- `capsulectl-book result build` seals a Result whose claims carry the optional member `reason` (AAC Evidence Result section 4.4; the vendored schema and vectors are capsule-cli#612's), and a Result carrying it round-trips through `disclose` and `verify --bundle`.
- The report page draws the reason: the runtime's generic Result page shows a claim's `reason` with the pack's `row.<ref>.reason.<code>` words, or the core words for the four core codes (capsule-viewer#345, #348). Only the `report` package's `View.ContractReport` draws that page today; `capsulectl-book report build` does not select it yet. The committed presentation pages in `report/testdata/presentation` carry the new runtime.
- `capsulectl` requires capsule-cli `v0.1.0-rc48` (was rc47) and capsule-viewer go `v0.20.0` (was v0.19.2); `report` requires capsule-cli `v0.1.0-rc48` (was rc45, whose Result schema refuses `reason`, so `report.Build` could not take such a Result) and capsule-viewer go `v0.20.0`.

### Fixed: `capsulectl/scripts/release-build.sh` checks for GNU tar before it builds (#895)

- The archives need GNU tar. The script now uses `TAR` when it is set, then `tar` if that is GNU tar, then `gtar`. If `TAR` names a tar that is not GNU tar, or neither `tar` nor `gtar` is GNU tar, it refuses before the build and says what to do (macOS: `brew install gnu-tar`, and unset `TAR` or set `TAR=gtar`). Before, macOS's tar failed at the first archive, after the launchers were built, unless `TAR=gtar` was set, which was mentioned only in a comment.

- **The capsulectl release carries `capsule-engine`.** Each `capsulectl/v*` release from now on
  includes `capsule-engine-vX.Y.Z-{os-arch}` for linux/amd64, linux/arm64 and darwin/arm64, built
  from the capsule-engine version `capsulectl/go.mod` pins (the file name carries the capsulectl
  version, not the engine's; `go version -m FILE` prints the engine's), listed in `SHA256SUMS` and
  covered by the release's build attestation.

### Changed: `capsulectl` v0.1.2 pins capsule-cli v0.1.2 (evidencebook-skills#444)

- `capsulectl/go.mod` requires capsule-cli `v0.1.2` (was `v0.1.1`; v0.1.2 changes no command or library, capsule-cli#663 and #664) and the `evidencebook` library at 93cd4a2a, main when this release was prepared (was 0024847b), so the plugins carry the library side of #1066, and capsule-viewer/go at main 7bb5b559 (was 335d67ab; `report/go.mod` too), which contains go/v0.28.0 with its page runtime that no longer prints "self-witnessed" under a witness's time-stamp on a receipt page (capsule-viewer#489; closes #1082), and capsule-viewer#513, whose receipt says when the witness's directory entry does not list it as independent and marks the reader's own witness; its page runtime is rebuilt in-tree at 645ce92d. The presentation fixtures' pages are rewritten from the new viewer. The pull requests below reached `capsulectl/` or the library it builds since `capsulectl/v0.1.1`, by merge title:
- Added:
  - feat(deal): an x-deal-v1 buyer's intent names the seller by commitment (#1031) (#1060)
  - feat(capsulectl): a buyer's x-deal-v1 opening names the seller, and its agreement cites it (#1031) (#1063)
  - feat(capsulectl): capsulectl-deal writes a recorded absence as recorded_absence (#116 PR 2) (#1037)
  - feat(deal): an x-deal-v1 copy carries the offer it rests on (#1065) (#1066)
  - feat(capsulectl): the witnessed member names the witness row's independent_of (#1073) (#1078)
  - feat(capsulectl): deal tick names each delivered and pending checkpoint's tick (#1083) (#1091)
  - feat(capsulectl): an x-deal-v1 copy carries the offer, and its receipt shows the item (#1065) (#1094)
- Fixed:
  - fix(deal): a History card with no deal writes deals: [] (#1074) (#1080)
  - fix(deal-skill): ask with approval_text when the user presses the button after a pass (#1030) (#1039)
- Tests and CI:
  - test(capsulectl): delete five internal/deal tests another test already covers (#1048)
  - test: delete seven duplicate tests and run the holder scenarios once (#1062)

### Changed: `capsulectl` v0.1.5 pins capsule-cli v0.1.5 and capsule-viewer go v0.31.0 (capsule-cli#710, evidencebook-skills#754)

- `capsulectl/go.mod` requires capsule-cli `v0.1.5` (was a commit pin, 10f1f56d), capsule-viewer/go `v0.31.0` (was ed9b0902), the `evidencebook` library and `report` at main 50bb9636 (were 57330906 and 871b0904), and agent-action-capsule/go at 44756b77, which `report` at that commit needs (was 8e126079). The report pages carry the viewer's wording since ed9b0902: results read met, not met or could not decide, re-grades are "blind checks", and on the EU AI Act page the requirement list's intro names every result a requirement opens to (capsule-viewer#990) and the week page's calibration line states re-grades, comparable pairs and agreed pairs apart (capsule-viewer#1020). The core carries capsule-cli#707's message wording. The presentation fixtures' pages and snapshots are rewritten from the new viewer.

### Changed: `capsulectl` v0.1.6 pins capsule-cli v0.1.6 and capsule-viewer go v0.32.0 (capsule-cli#736)

- `capsulectl/go.mod` requires capsule-cli `v0.1.6` (was a commit pin, 9acb91c6) and capsule-viewer/go `v0.32.0` (was v0.31.0). Report and receipt pages are drawn by the new viewer, with its Technical details section; the presentation fixtures' pages and snapshots follow it. The core's own pages need its `capsulectl-presentation` plugin from capsule-cli's v0.1.6 release.
- The release's core step checks only the capsule-cli files it takes against that release's `SHA256SUMS`: v0.1.6 also lists `capsulectl-presentation`, which the capsulectl release does not carry.

### Changed: `capsulectl` v0.1.1 pins capsule-cli v0.1.1 (evidencebook#1049)

- `capsulectl/go.mod` requires capsule-cli `v0.1.1` (was a commit pin, 8a857096, after rc54; rc53 before that), the `evidencebook` library at 0d182d04 (which carries `ReadShelfWindowFrom`, #1045) and `report` `v0.9.0`. The pull requests below reached `capsulectl/` or `report/` since `capsulectl/v0.1.0-rc53`, by merge title:
- Added:
  - feat(report)!: open settlement receipts with capsule-viewer's receipt modules (#869) (#870)
  - feat(goose): the Goose loop reference node runs on capsulectl-deal, its deals on x-deal-v1 (#624) (#833)
  - feat(capsulectl): countersign an x-deal-v1 deal (#865) (#881)
  - feat(deal): the other party's half for an x-deal-v1 keep copy (#850) (#885)
  - feat(capsulectl): your own x-deal-v1 copy carries the other party's half, and deal verify checks it (#850) (#886)
  - feat(capsulectl): refuse a /3 or /4 card whose deal was agreed after it was witnessed (agent-action-capsule#696) (#910)
  - feat(deal): deal check --history, a verified History in the sealed rules check (#666) (#897)
  - feat(capsulectl): answer an adjudicator in full and rule over four books (#861) (#893)
  - feat(deal): deal check --history reads a stapled history_card/2 (#666) (#924)
  - feat(capsulectl): one release carries the core and both plugins, at one version (#895) (#926)
  - feat(capsulectl): book report build --receipts opens receipts with capsule-viewer's modules; Mesh receipts carried (#869) (#880)
  - feat(capsulectl): deal report --html writes an x-deal-v1 deal's receipt page with the binary's own verify report (#935)
  - feat(goose): the node's signed settlement disclosure for loop step 06 (#920) (#921)
  - feat(capsulectl): deal tick --now stamps at once, whatever the schedule (#933)
  - feat(capsulectl): deal tick bounds the time it spends delivering pending checkpoints (#937) (#960)
  - feat(deal): a History card carries a cll witness's anchor receipt, and verify checks it (#891) (#957)
  - feat(deal): x-deal-v0 copies carry no witness chain (u225, #958) (#964)
  - feat(capsulectl): deal ruling check reports whether a dispute is decided by the disputed side's own word; deal ruling --decided-by rules only on that (#952)
  - feat(deal): carry the countersigned copy in the x-deal-v1 receipt page (#1015) (#1022)
  - feat(book): book acknowledge and book rebut; book close reports its held_bundle (#116 PR 4) (#1020)
  - feat(capsulectl): book respond prints the decided refusal reason on stderr only (#580) (#894)
  - feat(capsulectl): an x-deal-v0 receipt page draws with capsule-viewer's receipt modules (#869, EB2a) (#1006)
  - feat(capsulectl): an x-deal-v0 receipt page can say the holder's book's witness time (#869, EB2a-2) (#1023)
  - feat(report): file each claim's receipt under the subject of the records it cites (#116 PR 6) (#1029)
  - feat(capsulectl): carry the countersigner row's independent_of to the receipt page (#1019) (#1033)
- Fixed:
  - fix(capsulectl): deal compose seals only a refusal's signed members (#872) (#873)
  - fix(capsulectl): release-build.sh finds GNU tar or says what to install, before it builds (#895) (#939)
  - fix(capsulectl): the x-deal-v1 page shows local times and one witness line (capsule-viewer#423, #424) (#951)
  - fix(canary): sign the witness read with the log's checkpoint key (#959)
  - fix(capsulectl): an x-deal-v1 payment counts as an earlier payment to its merchant; Everyday Rules limits tested on v1 (#890) (#954)
  - fix(capsulectl): an x-deal-v0 history act with a broken link to its check marks the rules history incomplete (#955) (#969)
  - fix(deal): a witness that timed out reads as slow, never as a consent ask (#965)
  - fix(deal): a standing intent never authorizes an act whose rules could not evaluate a measured cap (#982) (#989)
  - fix(deal): the withheld bundle shows a payment record's settlement leg (#998) (#1004)
  - fix(capsulectl): a claim with no source note names whose it is; a seller's agent claims are not the buyer's unverified claims (#680) (#1034)
- Changed:
  - docs(capsulectl): witness vs countersign for a deal, and the default witness stated once (#862) (#864)
  - docs(capsulectl): install a release of the two launchers, at the core's version (#895) (#912)
  - refactor(capsulectl): the deal.open verbs call evidencebook's package deal (#899) (#918)
  - docs(design): cite public records, not chat links, and check for them (#861) (#936)
  - build(capsulectl): require the evidencebook library at main cc061f0e (#895) (#922)
  - refactor(capsulectl): word package deal's coded refusals in the CLI's terms (#899) (#945)
  - refactor(deal): deal check --history reads a stapled history_card/2 only (#962) (#970)
  - build(deps): draw the receipt page with capsule-viewer 8fe749b (capsule-viewer#437) (#971)
  - build(deps): repin capsulectl to capsule-engine 4a490697 (Everyday 0.3.10) and capsule-cli 16ec5bc9 (DeliverWitnessBy) (#972)
  - build(deps): the receipt page names capsuleviewer.receipt.wording.en/v1 (capsule-viewer#438) (#974)
  - refactor(capsulectl): the deal-book verbs call package deal (#899 phase 2b) (#986)
  - build(deps): draw the x-deal-v1 receipt with Steven's design (capsule-viewer#442) (#987)
  - refactor(capsulectl): the journal verbs call package deal (#899 phase 3b) (#988)
  - refactor(capsulectl): remove the temporary deal outcome-note seal verb (#462) (#909)
  - build(deps): repin capsulectl to capsule-cli ce4147ff (a continuity 409 is re-armed once) (#991)
  - build(deps): repin capsulectl to capsule-cli 052a8a6a (a continuity 409 refused again is re-anchored) (#992)
  - build(deps): repin capsule-viewer to bebf078 (the x-deal-v0 receipt lines, capsule-viewer#444); test the receipt seal's other cases (#993) (#994)
  - docs(skills): capsulectl's book and deal skills become one agent skill on five verbs (#995) (#1010)
  - refactor(deal-skill): move the scenario procedures into reference files (#1025) (#1027)
  - perf(capsulectl): race the tests without instrumenting modernc's SQLite (#1044)
  - perf(capsulectl): scan the page gate's script and style elements in one linear pass (#1040) (#1046)
  - perf(capsulectl): read a deal's window on the session's handle (#1040) (#1047)
- Tests and CI:
  - test(capsulectl): a windowed deal store fixture with ended months, and the CLI path over it (#852) (#853)
  - test(deal): the slow remote checker test bounds the wait, not the check's own work (#905) (#915)
  - test(report): an Example of the front door's three calls, rendered and sealed (#895) (#927)
  - test(capsulectl): fix main's red checks (#941): the refused edited-receipt page; a pin that names no anchor (#946)
  - ci: pull requests run fast checks; heavy suites run on main and nightly (#932)
  - test(pre-push): race only the packages a change reaches (#980)
  - perf(ci): run capsulectl's local test passes as a queue over one binary per package (#1042)

### Fixed: a copy made for someone else prints the sender's times (#1156)

- `capsulectl deal report --share counterparty|adjudicator --html` and `capsulectl deal history --html` (a History sent to someone) now tell the page it is a shared copy (`trust.copy: "shared"`), so the recipient reads each step's time in named UTC, as the sender did, instead of in the recipient's own zone. Your own copy is unchanged and still prints your zone. `capsulectl` requires capsule-viewer/go at `fbf08aa` (capsule-viewer#624), whose receipt modules read the flag; the committed presentation pages and snapshots are rebuilt on it.
- Not covered: `capsulectl-book report` pages come from the `report` module, whose pinned viewer is older and which has no audience, so they still print the reader's zone.

### Added: `capsulectl-book` serves a Terms Pack by digest and reports over the answer (#753, #606)

- `book respond` and `book doctor` read the packs the holder opted in to in the profile's `book/derivations/*.json` (one file per pack: `document`, `recipients`, `forms`, `fields`, `proofs`, read exactly; `proofs` is on unless `false`). A pack not listed stays refused `derivation_unsupported`; a bad file (or a member that is `null`) stops every answer and names itself, and `respond`'s help says so; two files holding one document must declare it alike. `doctor` lists each served digest, its grants, and a pack with no recipient or no proofs.
- `book result derived-inputs --response ID` prints what the holder answered as the book recorded it: `{response, derivation, anchor, proven, records: [{digest, leaf_index, fields}]}`. `proven` means each row's digest was checked in the holder's log at a signed checkpoint; the field values are the holder's word, and no proof shows that no row was left out.
- `book report derive --response ID --pack DIGEST --result FILE --out FILE [--allow-unproven]` seals the Evidence Result an evaluator produced over that answer and writes the Evidence Bundle with `contract-report/v1`, which `book report build` renders and `capsulectl verify --bundle` checks. The Result is the requester's; the holder signed its answer. `--result -` reads stdin. It refuses an existing `--out` before sealing, takes the conduct packs and the profile key as `close` does, and reports `result_record_id` when a failure comes after the seal.
- `capsulectl/go.mod` moves to the evidencebook library at the commit of #748.

### Added: `capsulectl-book` keeps a book store split by time window, and reports over a range of windows (#689)

- `capsulectl book window init --period day|week|month|quarter|year` (default month) creates a profile's book store as one book per window, instead of `store init`. Windows are calendar periods in UTC, and a store's window is fixed when it is created; the command prints `window: month (calendar months, UTC), fixed for this store`. `store init` still creates one JSONL book and leaves a windowed store as it is; an existing JSONL book is unchanged. On a windowed store every write lands in the current window, `respond` answers from the window a request pins (recording the answer in the current one), the profile's Terms Packs and disclosure policy apply in every window, `close` and `reconcile` take a period inside the current window, and `book migrate` is refused.
- `book window list`, `book window roll` (close ended windows so last period's final checkpoint exists without a new record), `book window chain --from --to --out` (the `window_chain/v1` a requester or auditor is handed) and `book window publish` (deliver each closed window's final checkpoint to the profile's witness; the core's `cll checkpoint status|publish` cover the profile's own log until capsule-cli#622).
- `book report derive --chain <file> --response <id> ...` seals one Result over a holder's answers, one per window, and writes the bundle only when its coverage has no gap; `book report coverage --bundle --holder-checkpoint-key` checks it and names every gap; `book report build --holder-checkpoint-key` states the covered range on the page and writes no page over a gap. Without witness receipts a chain shows continuity only as the holder signed it, and no check shows that an answer holds every row of its window.

### Added: `capsulectl book window convert`, a JSONL book continues in a store split by window (#808)

- `book window convert --period P [--grace G] --yes` closes a profile's JSONL book for good and creates a windowed store that continues it. The book stays at `book/log.jsonl` and its records never move. The first window starts at the first whole second after the close and is partial (`partial` in `book window list`). The notice states that the conversion is one-way, the same key continues, and it is not a clear. It refuses a reproduced book, an unmigrated `cll.jsonl`, a store already windowed, and a run without `--yes`. A rerun reports the conversion already made.
- After the conversion, `close` and `reconcile` over a period that begins before it are refused with a hint. The period in progress at the conversion cannot be closed afterwards in either book: close the last whole period before converting, or convert at a period boundary. A record of the old book that a verb names is refused with a hint.
- `book window chain` from the first window carries the book as the chain's predecessor (chain version 3). Where the profile names a witness, the book's final checkpoint is queued in `book/witness.json`, and `book window publish` delivers it. With no witness, the conversion says the predecessor is unwitnessed. The core owns the partial first window's log.

### Changed: a new `capsulectl-book` store is split by month windows (#805)

- `store init` on a book profile with no store now creates a windowed store with month windows (calendar months in UTC, fixed for good) and prints `capsulectl: window: month (calendar months, UTC), fixed for this store` on stderr. `book window init --period day|week|quarter|year` fixes another window instead, and `--period none` one JSONL book for the store's whole history. A reproduced scratch book (`SOURCE_DATE_EPOCH`) and a profile whose pre-book cll.jsonl still holds entries or a checkpoint stay JSONL, and store init says so; an existing store is unchanged.
- The book plugin declares a windowed store's window logs to the core (capsule-cli's `OwnsLogID`, capsule-cli#622), so, with capsule-cli v0.1.0-rc51 or later, `cll checkpoint status` and `cll checkpoint publish` work on the current window's checkpoints and `cll proof verify` on any window log's; `book window publish` delivers closed windows' final checkpoints.

### Added: a window's grace in capsulectl-book (#807)

- A windowed book store keeps a grace for a Close over an earlier window (evidencebook#807): `book window init --grace` fixes it with the window (whole days such as `7d`, or a duration such as `36h`, shorter than the period; default 7 days for month, quarter and year windows, 1 day for week, none for day), and `store init` and `book window init` print it (`window: month (calendar months, UTC), closes 7 days after it ends, fixed for this store`). `close` and `reconcile` over a period inside a window in its grace work in that window's book, and `close` names the window it sealed in; its `--bundle-out` there is anchored at that window's checkpoint, and its disclosure record goes in the current window, since a window in grace takes only Closes. `book window list` shows each window's `closes_at` and `in_grace`; `book window roll` and `publish` queue and deliver each window's boundary checkpoint to the witness with its final one; `book window chain` over a window in grace says when it closes.

### Fixed: `capsulectl book card register --out` syncs the statement file before linking it (#697)

- The statement file's contents are flushed to disk before it is linked to `--out`, so a crash or power loss after the link no longer leaves an empty or partial file at `--out`. The directory is not synced, so after a crash the file may still be missing.

### Changed: x-deal-v1 checkpoints the adjudicator's case book, one per deal (#615)

- x-deal-v1: the adjudicator's case book is one per deal and adjudicator, at a log id both parties compute (`xdealv1.CaseLogID`), and a holder refuses a ruling on any other log, so a ruling counts only from that log and a second, different ruling at one place is a fork the status reads (`conflicting_final_rulings`). A case book's stamp proof binds to the adjudicator key the agreement names, so the adjudicator checkpoints with that key; a forked case book makes no checkpoint claim. A ruling is admitted from the adjudicator whoever carries it, so a party can forward the ruling it received with its naming statement. An adjudicator holding a deal's case book admits the parties' deal-book records, to check each named its ruling. `xdealv1.HeldRuling` finds a held ruling by the record digest a statement names, and reports one not held as unavailable. PROFILE.md §4 "The case book", §5. Rust and Python have these rules too (#774, #775). evidencebook#615.

### Added: an adjudicator's case rules in `xdealv1` (#779)

- `xdealv1.CheckCase` reads a dispute and one or both parties' adjudicator copies as a case for one adjudicator. It returns the deal, the row, both sides' keys, what was read of each side's book, the agreement, the forum, the rules digest and the case log. It checks:
  - the dispute is signed by a party of the deal and names the adjudicator;
  - each copy is an adjudicator copy whose agreement names the adjudicator;
  - the copies are one per side, of one offer;
  - with two copies, each agreement names the other copy's signer, and both name the same adjudicator terms and forums;
  - with one copy, the other side's key is that agreement's `counterparty_key`;
  - the dispute is read against its own agreement when that side's copy is given, and otherwise its forum against the agreement's forums.
- `xdealv1.CheckCaseRecord` reads a later withdrawal or challenge of a case. A withdrawal must be of the case's row, and a challenge must name a ruling the case book holds.
- `xdealv1.SealRuling` seals a ruling once. The body must be the case's: its row, keys, read and rules digest. The same body again is the existing record. Once a row has a final ruling, it takes no other ruling (`ErrRulingConflict`): the adjudicator never replaces a final ruling, and a challenge of it records disagreement.
- capsulectl-deal's `deal ruling` and a hosted adjudicator call these functions, so both apply the same rules. Rust and Python: #774, #775.

### Added: x-deal-v1 reports whether a disputed row is decided by the owing side's own word

- `xdealv1.DecideCaseOwedBy(g, owedBy, through)` reads a gathered case (`GatherCase`) for its row and reports one of two things. It reports `Decisive` when the other side signed the dispute and the side that owes the row has itself stated `not_met` on the row, in a record it signed, and has not stated otherwise since. Otherwise it reports `NeedsPerson`, with the reason. The decisive result names the deciding record (digest, record id, seq, record time and what timed it).
- `xdealv1.DecideCase(g, through)` is deprecated: it takes the owing side to be the side that did not sign the dispute.
- The caller gives `owedBy`, the row's `owed_by` in the signed offer, after verifying that the offer is the one the case's agreement cites, signed by the offerer and sent to the other party. A gathered case does not carry the offer.
- Anything else needs a person:
  - a dispute signed by the owing side itself, or by neither side, or an `owedBy` that is neither `buyer` nor `seller`;
  - no statement on the row, a later statement other than `not_met`, or a latest record stating two values on the row;
  - none of that side's records read;
  - a fork in its book, or the copy of its book the other side holds not read (GatherCase finds a fork against that copy);
  - a sealed ruling's `read` that does not reach that side's book.
- Free text, such as a perform record's `observed`, decides nothing, and neither does the other side's word. Given a sealed ruling's `read` for that side, the check reads only that far, so checking a sealed ruling again gives the answer it was sealed on.
- It only reports: the ruling is still sealed by `SealRuling`, and the ruling record does not carry the decision (no wire change).
- The rule is Ethan's (2026-11-25), with Sherlock2's tightenings (buzz 4ec88700 and 319f98a4).
- Rust and Python have neither function; the port is frozen with `GatherCase`'s (#875, #876).
- `GatherCase` also reads, for each side, the records of that side the other side's opening copy carries. A record there that differs from a source at its seq, or two of them at one seq, is a fork like any other: it shows in `fork_at` and in the ruling's `sources`, and when no held copy settles it, the book read and the ruling's `read` stop before it. A record past the end of the book read is kept in the new `CaseSide.ShownPast`. Before this, a fork shown only in the other side's opening copy was missed (#944).

- `report.Build` hands the page of a report over a case set each case's first-source UTC day as the page setting `caseDays` (capsule-viewer's `emitter.OfflineOptions.CaseDays`, from capsule-viewer/go v0.30.1-0.20261202184723-1bbbec99462b), so the viewer draws each conversation under its case's day instead of one unknown day (evidencebook#1227, 2 of 3).

- A report over case books may read backfill-only for the conversations its cases hold while the case books also hold other published records: `report.CheckCaseSet` and `VerifyCaseSet` count each case's `imported` and `own` records, add `SourceBackfillOnly` and `Own` to the coverage, and refuse a backfill-only Result only when a case holds no record marked as imported. The page banner then says that every case holds records the holder marked as imported and that the K other published records are not marked as imported, and the page limit says the imported mark is the holder's own word. `report.CaseDays` and `Page.CaseDays` give each case's first-source UTC day for the page setting `caseDays` (evidencebook#1227).

### Changed: a case-set page's notice follows the report (capsule-viewer#963, #1300)

- On a page `capsulectl book report build` writes over a case set, the case-set notice (how many cases, what each carries, the limit, each case's line) is now the element directly after the report instead of above it, so the page opens with the report's title band. Its words and markup are unchanged. `capsulectl book report build` writes it there too: capsulectl now requires `report` at main 871b0904 (#1301).

### Fixed: `book case set seal --help` says `--payloads none` withholds every payload (#1260)

- `capsulectl book case set seal --help` said `--payloads none` withholds "the payloads, the conversation text", which read as if only the conversation were withheld. It now says what `none` has always done: every record's payload is withheld by digest, the judge reports and the conversation text alike, while every record's Capsule and header still travel. `--payloads selected` carries every payload. Behavior is unchanged.

- A report page's browser title is its presentation title, the one its header shows (capsule-viewer#1080); with no title, or a blank one, it stays "Evidence Graph". A wording pack's `page.title` still wins, and a diagnostic page keeps its own title. Pages already sealed are unchanged and still check. In the Go module `evidencebook/report`; `capsulectl book report build` has it too, now that capsulectl requires that commit.

### Fixed: a case-set check refused for a wrong holder key no longer names the key the bundle is anchored under (#1263)

- `report.VerifyCaseSet` refuses a bundle not anchored under the holder checkpoint key given with "the bundle is not anchored under the given holder checkpoint key (<key>): obtain the holder's checkpoint key from the holder, never from the bundle; if this key came from the holder, the bundle is not the holder's", naming only the key the caller passed. `report.CheckCaseBundle` finds a case bundle under another key with "its bundle is not anchored under the holder checkpoint key the set is checked under (<key>); a case bundle under another key is not the holder's case". Before, both printed the key the bundle is anchored under, so a caller with a wrong key was handed one to paste back, against the rule that the holder's key is obtained independently of the bundle. A bundle whose checkpoint is not signed is refused as unsigned ("the bundle's checkpoint is not signed, so it is anchored under no key") rather than as a key mismatch, and a case bundle's unsigned checkpoint now reads "its bundle's checkpoint is not signed" (was "anchor"). `capsulectl book report coverage` prints the new text too: capsulectl now requires `report` at main 871b0904 (#1301).

- `report build --charts` writes `usermeta.capsule.values` as an empty list, not `null`, when a keyed chart selects no rows, so the viewer's check accepts the chart (#1226).

### Added: `deal settle --sent` runs through the check-plugin/v0 contract when the profile's rules checker is pinned with `protocol: check-plugin/v0` (capsule-emit#536)

- The pinned plugin must answer `allow` before a payment or refund is counted. The answer and a linked action record are sealed in the profile's own log. A `refuse`, a plugin failure, or an `ask_human` sends nothing; an `ask_human` resumes only with a person's answer signed by a pinned approver key (`--approval`), bound to this log and this action, once. A send that is committed but whose record cannot be sealed exits 4 and sends nothing again; the record is recovered as `check-record-recovery` describes (#1365). The deal's own rules checker joins the contract through a hidden `check-adapter`; its pin needs `"send_payload": true`.
- Changed, for a profile pinned to the contract only: a send is now refused when neither its check nor the re-run could be evaluated, where before it went ahead. A pin without `protocol` and `deal check` work as before.
- Changed: `capsulectl` requires capsule-cli at a main commit (9acb91c6), and `internal/deal` uses the neutral names capsule-cli's core now carries (#1326).

### Added: a committed `deal settle --sent` whose check record was not sealed recovers the record (#1365)

- The send now commits what authorized it, the frozen `check-action-record/v0` request that names the check answer the gate used, in the same transaction as the send. Every seal of the record, the first and each recovery, publishes that stored request, so one send has one record linking its own answer, and an attempt whose send another attempt committed seals nothing.
- Running the same `deal settle --sent` again after the exit 4 seals the record, or `deal settle --deal ID --check CHECK_ID --finish-check-record` does (it reports `already_sealed` when the record is there). Neither asks the plugin again, sends again or spends an approval again, and a record a person's approval released keeps both answers. `--check-record-request FILE` takes a request file and refuses the recovery when its record differs from what the send was committed with.
- The exit 4 message no longer prints the request; it names these two ways. `deal_v1_sends` gains a `binding` column, added when an existing store is opened; a send made before it has none and has nothing to recover.

- capsulectl builds against capsule-cli v0.1.11, with capsule-emit `go/v0.7.0`, checkpointed-local-log `go/v0.5.0` and agent-action-capsule `go` v0.27.1 pre-release `c37f241b9d8c`, the versions that release is built with ([capsule-cli v0.1.11](https://github.com/action-state-group/capsule-cli/releases/tag/v0.1.11)). With it, a card's "Why I'm asking" puts a full stop between two reasons when the first ends in a shortened title inside brackets, and `profile show` lists `TrustedCOSEKeys`.

### Changed: `book close` names a period that runs across windows (#1275)

- On a store split by window, `book close` and `reconcile` over a period that runs across windows (an ISO week across two months on a month store, say) now refuse with their own reason: the period, the first and last window it touches, and that neither command ever takes it on this store, whose window is fixed. The message also says what store closes such a period: a new profile with a window that holds it whole (week windows for ISO weeks), or with one book and no window (`book window init --period none`, then `store init`). Before, they gave the general refusal for a period outside the current window and any window in its grace, which read as if a later run could succeed. `book window init --help` and the book skill's reference say the same.

### Fixed: `capsulectl-book close` closes a period that ends before the book's first record (#1234)

- A day, week or month wholly before the book's first record closes as an empty window, the same way a later period with no records does, instead of being refused with "the log holds nothing committed before the period ends". The Close states no counts and its head is the book's first record (committed after the period ended); a second close of the period finds the first (`already_closed`). A peer bundle whose first record is after the period gets the same empty window. `--since-last` treats such a Close as having reached no position, so the next Close still starts at the first record. A book with no record at all is still refused. `report.sh --period week` over a quickstart whose records all sit on one Wednesday no longer stops on the Monday before it.

### Added: the company's specs and their vector sets, moved from agent-action-capsule (agent-action-capsule#853)

- `spec/` holds the specs of the judgment extension, deal reconcile, contract report, evidence plan IR, verification display, standard history, history frame and the Outcome and inference-service history profiles, and `testdata/` holds their 15 vector sets (422 cases), byte for byte agent-action-capsule `8fc903a2719bd2ef2c39d7690021994dd8d38040`. `VECTORS.md` lists them and `scripts/check_vector_index.py` checks each set's checksums and case count.
- The vector tests and generators of those sets move with them: Go tests in `evidenceplan/`, `standardhistory/`, `inferencehistory/`, `personalhistoryoutcome/` and `witness/`, Rust tests in `rust/evidencebook-deal/tests/`, Python tests and generators under `python/`, schema checkers under `schemas/`, TS tests under `ts/test/`. The verifier libraries stay in agent-action-capsule and the tests import them; the root module requires its `go` v0.27.0 (was v0.25.0) and `evidencebook-deal` requires the `agent-action-capsule` crate 0.16.0 (was 0.15.0).
- The CI job `company-specs` runs the index check, the Python tests, the schema checkers and the TS tests against agent-action-capsule's default branch head.
- `testdata/card-registration-v0/` replaces the trimmed `testdata/card-registration/vectors.json`: the full set, with the two cases over 100 KiB that the trimmed copy left out.

- Breaking: a correlation subject names a record when the identifier is the whole value of its `subject_ref` or of its `correlation.exchange_id`, and a record with both is answered for each. A record that only cites a `subject_root` with that `subject_id` is no longer answered (#1513, from capsule-evidence's store). A responder can therefore serve a record under a `subject_ref` that was unreachable before.

### Added: the other party's half in an x-deal-v1 keep copy (#850)

- `ForeignBundle` builds an Evidence Bundle of a book log the caller holds but does not own, from the records it received and the owner's own signed checkpoint, through the same producer a book's own bundle uses: every record up to the checkpoint is carried and only the root is disclosed.
- `xdealv1.HeldCounterpartyHalf`, `MakeCounterpartyHalf` and `VerifyCounterpartyHalf` build and check the bundle extension `x-deal-v1-counterparty-half`: the counterparty's agreement, as such a bundle of their deal book, with the stamp proof that covers it. It is the object the History card reads for "stamped by both", so a receipt made from the copy and the card read one rule. It shows their signed, stamped agreement, not that they confirmed a later record. PROFILE §10 says who may carry it (the holder's own copy only) and what a reader checks.

### Changed: the counterparty's copy keeps the item, amount and order number (#677)

- **What changed.** A deal's counterparty copy (`deal report --share counterparty`) now seals three more members in its report, as Steven ruled: `item`, the item the deal agreed (where the user sells, the offer the buyer accepted); `amount`, `{minor, currency, kind}`, `paid` where the user buys (net of what came back) and `agreed` where the user sells; and `order_id`, only an order number a signed merchant email from the deal's own counterparty confirms. Each names only the copy's own counterparty's leg and is absent when the deal has none. Everything else stays withheld, and the adjudicator's copy is unchanged.
- **What the list of what it leaves out says.** It now reads "place and condition details" instead of "item, place and condition details", unless the item holds a withheld detail (an address, a name, a payee, a contact, a card, a code, a condition, a limit, or a number of four digits or more), which keeps the item out of the copy and the old words in the list.
- **x-deal-v1.** Its counterparty copy already carries the signed offer (item and price) and the signed settle records with their order reference; a test now holds that.

A date inside a check's text ("2 nights from 2026-12-10") is no longer refused as a raw phone number: a phone-shaped run that is only ISO dates set apart by white space passes the personal-data scan, and a real number beside a date, or a date glued to digits or phone punctuation, is still refused (evidencebook#791).

### Added

- Package `deal` seals a deal's acts and what each side says of them in the holder's deal book (#899): `Store.Perform` (deal.perform, authorized over the deal's journal and gated on the other side's stamp proof), `Store.Statement` (deal.statement), `Store.Settle` for a payee leg (deal.settle), `Store.Dispute`, `Store.WithdrawDispute` and `Store.Challenge` (deal.dispute) and `Store.Status` (deal.status). `Store.Authorize` and `Store.DealJournal` run x-deal-v1's authorization over a deal's journal records, and `Store.SettlementAt` reads a deal-book record's settlement member. A call whose deal book another write moved after it read the book is refused with `CodeRecordRetry`, and the same call made again decides again. Each call made again with the same input returns the record already sealed. `Config.ReceiveProfile` gives the first-act gate its profile, and `Open` creates the `deal_v1_events` and `deal_v1_sends` tables capsulectl-deal writes.
- `xdealv1.StatusProvider.Status` gives a deal book's status value now, without a stamp. `xdealv1.MerchantOrderType`, `xdealv1.NormalOrigin`, `xdealv1.CardLike` and `xdealv1.CardPrefix` give the profile's private payment reference type and its checks, which `Store.Settle` holds a `payment_ref` to.
- Seven more `deal.Code` refusals for these calls: `CodeNoAgreement`, `CodeDisputeOpen`, `CodeChallengeUnknownRuling`, `CodeSettleWhichRow`, `CodeSettlePayer`, `CodeSettleRefunded` and `CodeSettleNegative`.

### Added: `capsulectl deal admit`, sealing capsule-engine's admission decision for an x-deal-v1 deal (#626)

- `deal admit --deal ID --input FILE` takes the output of `capsule-engine admission evaluate --admit FILE` and seals its admit body, exactly as printed, in the profile's journal as an x-deal-v1 `admit` record. It then prints the record's digest. Before this, no command wrote the admit that `deal agree` must cite, so an x-deal-v1 deal could not be agreed outside the tests. The refusal follows the engine's `admits_deal` (an ASK, a NO, or a LIMIT whose tier does not hold the deal) and says to answer the asks in capsule-engine. A body that is not exactly the engine's is refused, and so is one that disagrees with the verdict, tier, rows or pack it came with. It cannot tell which counterparty or amount the decision was made for, so pass the output of the run on the deal's own counterparty and amount. Each deal has one admission decision: a second one is refused, and so is a deal already agreed (to decide again, start a new deal). A re-run with the same input prints the same digest. One engine output is sealed for one deal only, since its admit's nonce is drawn for one record. The record carries no deal id (x-deal-v1 PROFILE §3), so the plugin keeps the binding itself.
- `deal agree` cites the deal's own admission decision when `--admit` is left out. It refuses an `--admit` that `deal admit` sealed for another deal, or that is not the deal's own.

### Added: package `deal`, the Deal API's `deal.open` (#899)

- New package `github.com/action-state-group/evidencebook/deal` seals an x-deal-v1 deal's opening records on the holder's own shelf. A `Store` opened over a shelf and a handle on its SQLite file offers these calls:
  - `Offer`: an offer or a counter-offer, sent whole.
  - `CancelOffer` and `DeclineOffer`.
  - `Admit`: seals capsule-engine's admission decision, read by `ParseAdmission`, which refuses a decision an agreement cannot cite.
  - `Agree`: the agreement that opens the deal book, returned with its stamp proof.
  - `NoteReceived`: records what `Shelf.Receive` kept of the other side's records.
  - `SealInBook`: the one writer of deal-book records.
- The package also has the read calls `Deal`, `HeldOffer`, `OwnBook`, `NoLayer`, `Repair` and `OfferPair`, and `MarkWritten`. They are there for capsulectl-deal's other verbs and are not a stable API yet.
- Every call can be run again after a failure without sealing a record twice.
- The store keeps its state in the tables capsulectl-deal already uses (`deal_versions`, `deal_sent`, `deal_v1`, `deal_v1_offers`, `deal_v1_admits`), with the same schemas, so an existing deal store opens unchanged. capsulectl-deal moves onto these calls in a following change.
- `xdealv1.SealRuling` now appends through the same place-taking helper as the deal-book writer. Its behaviour is unchanged.

### Added

- Package `deal` completes the Integrated Design's Deal API (#899 phase 3):
  - `Store.Check` (deal.check) seals the caller's check and verdict. It evaluates nothing, refuses a verdict with no rules block, and treats a verdict's rules members as the caller's claim.
  - `Store.SealJournal` and `Store.Steps` are the one writer and reader of a deal's journal records and local step list. Each record is held to the profile's checks and the caller's local values, and to x-deal-v1's authorization walk, before it is sealed. While a payment is in flight, a record that changes the deal's details is refused (`CodeInFlight`).
  - `Store.SendPayment` and `Store.Settle` with a check seal a payer leg: the send opens before the rail, and the leg is sealed when the rail answers. `Store.SendOf`, `Store.CheckRecord` and `Store.CloseSend` support them.
  - The package doc and docs/GUIDE.md index every call against the design's names, including `book.card`, `book.ask` and `book.answer`, which live on the shelf. A runnable Example opens a deal and seals an act with this module alone.
- `dealprofile.CheckText` runs the personal-data and wording scans over a record of any profile. `xdealv1.CheckJournal` runs the authorization walk on its own.

### Changed

- `xdealv1.CheckActs`: an act under a standing intent whose verdict carries no rules block now needs the person's signature over its approval digest (`ActAuthorization.RulesNotRecorded`; Sherlock2's ruling u234, ops evidence-network/inbox.md:669, 2026-11-25). capsulectl's verdicts always carry a rules block, so none of them is affected.

### Changed: a placed deal's coverage line and findings name the deal book once (#797)

- `DealCoverage.Line` reads "deal/…, placed in window 2026-09, is answered over its whole book, …", in place of "deal deal/…, placed in window …, answered over its whole book, …", which named the deal twice. The coverage and chain findings for a placed deal read the same way: "deal/… of window 2026-09 has no answer", in place of "deal deal/… of window 2026-09 has no answer", and likewise for two answers, an unproven tree and a deal whose tree does not extend its close.

### Added: `capsulectl deal history --html FILE` draws the sent-History page (#1143)

- `deal history --html FILE` also writes the page of the History it sends, drawn with capsule-viewer's History module (`capsuleviewer.history-selection/v0`, capsule-viewer#569, carried for Go by capsule-viewer#582) and the page runtime: rows, the refusal for a file whose pick does not match, and the core's verification section with "For checkers", which names `capsulectl deal verify --bundle FILE.html`. It goes only with the default `--audience history`, never with your own copy. Tests draw the page for a History that checks out and for one changed after sealing, and run the printed command on each: VALID on the first, INVALID on the second.
- `capsulectl` requires capsule-viewer/go at the commit that carries the module.

### Added: a card checkout's payment on x-deal-v1, under the merchant's order number (#771)

- **`x-deal-v1.merchant_order`** is the profile's one private payment-ref type (x-deal-v1 PROFILE §5): the merchant's order number, trimmed, and the checkout's origin in normal form (scheme and host, lowercased, punycode). `deal settle --payment-ref-type x-deal-v1.merchant_order` takes `--payment-ref-origin ORIGIN`. No other `x-` type is accepted.
- **When the checkout shows the order number before you pay,** the pay check's `payment_ref` is that number, and it binds the payment as a Lightning hash does: a different `--payment-ref` is refused.
- **When it does not,** the pay check says `"payment_ref_after_payment": true` and carries no `payment_ref`; the order number is given with `deal settle --status settled`. `deal report` (`row_notes`, beside the report) and `deal settlement` (the row's `notes`) then say the payment reference was recorded after payment. A checkout that failed may leave the order number out.
- **No card data in a reference:** a `payment_ref` or order number that is a card number (13 to 19 digits, spaces and hyphens set aside, with a card network's prefix and the card checksum) is refused, at `deal check` and at `deal settle`. When the merchant's order number is what looks like a card, the payment is recorded with no reference: the pay check says `"payment_ref_after_payment": true`, `deal settle --status settled` takes `--no-payment-ref`, and the row says no payment reference was recorded.
- On a deal whose other side keeps no signed records, the payment row says the record is one-sided. When both sides' legs carry the merchant order, the payment check reads them `unjoined`, and the row says why.

### Added: a deal with a party that keeps no signed records of its own, on x-deal-v1 (#762)

- **An offer whose `to` is null** is to a party that runs no deal tool, such as a shop. It stays with you, and there is nothing to send. You agree to it yourself with `deal agree`, at once, once your admission decision and intent are sealed.
  - The agreement says the other side runs no layer: `counterparty_layer: false`, with no counterparty key, and `seen` null on every record of your book (x-deal-v1 PROFILE §4.7).
  - Your first payment or act goes ahead without the other side's stamp proof, and is marked so.
  - The deal reads as any other: settlement (the payment check says why it cannot run: there is no key for the other side), report, bundle, `deal list` ("counterparty: keeps no signed records") and the Standard History card, which counts the deal from its first act.
- **`deal receive` refuses an offer whose `to` is null,** because no one can answer it.
- **`deal agree` on an offer you received** now refuses one that names another key, or no key, instead of sealing an agreement the other side would refuse.
- An offer to no key that an earlier version kept with `deal receive` stays listed as `offer_received`, and can now be neither agreed to nor declined, since no one can answer it.

### Changed: capsulectl-deal reads its own deal formats on capsule-cli v0.1.0-rc50 (#735)

- **`capsulectl book report --receipts` refuses a receipt the deal plugin's `capsulectl deal verify --bundle` does not call VALID**, naming the failing findings, through report v0.7.0's `Receipts.Gate` (#813): capsule-cli rc50's page gate reads no deal section. Only `--receipts` needs the deal plugin installed.
- `capsulectl/go.mod` requires capsule-cli v0.1.0-rc50, whose core no longer checks deal formats (capsule-cli#609), and report v0.7.0. capsulectl-deal now holds those checks itself, copied from capsule-cli v0.1.0-rc47 and credited: the deal report (x-deal-v0 and x-deal-v1, with the x-deal-v1 report rule), a stripped copy, the cadence chain (x-cadence-witness/v0) and its receipts, a sale's threads (x-deal-sale/v0) and a History selection (x-history-selection/v0). It reads them through the core's extension reader seam (`cli.ExtensionReader`), so the core's own result is never weakened.
- **`capsulectl deal verify --bundle FILE [--witness-directory FILE]`** is the reader verb: the core's `verify --bundle` with the deal reader. `capsulectl verify --bundle` in the core alone now checks only the neutral parts of a deal copy, and leaves its deal section uninterpreted. The plugin's page gates, its nested verdicts (a sale's threads, a History's deals, a composed page's members) and its share record go through the reader too. The plugin's page writers refuse a copy whose deal section does not verify: `deal report --html` (with `--share` too), `deal note --kind act --html`, `deal close --html` and `deal compose --html`; an x-deal-v1 `deal report --bundle` (with `--share` too) refuses a copy whose standalone report does not verify. The core's generic verbs (`capsulectl presentation list`, `presentation build`, `bundle --html`) read no deal section, so they can build a page for a copy whose deal, or nested deal, fails: a History whose nested deal fails is INVALID through `capsulectl deal verify`, but `presentation build` writes its page.
- **`capsulectl presentation build`, `presentation list` and `bundle` no longer check deal sections; check a deal copy with `capsulectl deal verify --bundle` or the deal plugin's page verbs.** On capsule-cli rc47 those core verbs refused a page for a copy whose deal section failed; on rc50 they build it, and the page lists each deal kind as "not interpreted by this page's checks" (pinned by `scripts/check-deal-pages.sh`). An optional reader for the core's page verbs is capsule-cli#624.
- **One difference from rc47, by the seam's design:** a copy with a valid cadence chain beside a failing direct witness receipt now reads INVALID. rc47 let the cadence claim replace the direct one and read VALID; the core now keeps its own failing claim beside the reader's (`reader_witnesses`). Every other copy of the rc47 goldens (#738) reads as rc47 read it.
- The x-deal-v1 report rule is the plugin's own, no longer registered with the core (`SetDealV1ReportVerifier` is gone from capsule-cli).
- Every line that told the user to check a deal copy with the core's `capsulectl verify --bundle` now names `capsulectl deal verify --bundle`: the receipt page's verify command, the receipt email's lines, the `deal report --bundle` help, and the deal skill's SKILL.md and README.md.

### Fixed: a held private value typed as an x-deal-v1 merchant order's `payment_ref` no longer passes the share gate (#1123)

- The gate scans a counterparty or adjudicator copy with every leg's `payment_ref` value blanked, because the signed leg travels whole. It now also reads each reference's own text against the deal's private values (a held email, phone, name, place or code, in the forms the gate already matches), so a value typed as the order number refuses the copy with the gate's usual message. Only what a checkout order number legitimately repeats is left out of that read: the payment references themselves and the merchant email's own order id and tracking number, so a real order number still passes. The audit copy already scanned its exact bytes and is unchanged.

### Changed: package `deal`'s refusals name its own calls (#899)

- A refusal that tells the caller what to call next names this package's call (`Store.Admit`, `Store.NoteReceived`, `Store.CancelOffer` and the rest), where it named a capsulectl-deal command before; a caller that matched the old text should match `Code` instead.
- `InputError` and `ConflictError` carry `Code`, of the new type `Code`, and `Args` on those refusals: 16 constants (`CodeAgreeNoAdmit`, `CodeDeclineAgain` and the rest), each with the values its message names, so a caller can tell the refusals apart without matching text, or word them in its own terms. The constants are stable; their values are for the caller's own process.

### Added: the receipt page of a guest run (`deal report --guest-run`)

- `capsulectl deal report --guest-run` (with `--html`, on an x-deal-v1 deal): the receipt page of a guest run, which takes no dispute, offers and announces none and says "You cannot dispute a deal in the guest run." (capsule-viewer's `guestRun` option; evidencebook-skills#990). Without the flag the page is written as before. The records and their dispute window are unchanged.

- `capsulectl-deal`: `deal check` on an x-deal-v1 deal now keeps what the pinned `guard check` read, as a
  `rules_check_input` record on the private book `deal/<id>/rules`, named by the verdict's `rules_input`. The new
  `deal rules-result --deal <id> --check <check id>` replays it and seals an Evidence Result with one claim per rule
  (evidencebook#1379).

### Added: a deal payer send can commit what authorized it with the send (#1365)

- `deal.SendIn.Binding` is called once `Before` has returned nil, and its bytes are stored in the send's own row, in the transaction that commits the send; `deal.Send.Binding` reads them back. The store keeps them opaque.
- `deal_v1_sends` gains a `binding` column. `deal.Open` adds it to a store created by the previous schema.

### Changed: the deal skill teaches x-deal-v1 (#626, B6)

- **SKILL.md teaches the x-deal-v1 flow.** A deal between two parties, each with its own book, in order:
  - offer, and `deal receive` on the other side;
  - admission on each side (`deal admit`);
  - the user's intent with the opening;
  - the agreement exchange;
  - the final review (`deal check`), and the user's answer with the card they saw;
  - the payment (`deal settle --sent`, then `--status`) or another act (`deal perform`);
  - statements;
  - reading the deal once a checkpoint covers it.

  Booking (a commit check and `deal perform --act book`, or a payment), signature (a commit check and `deal perform --act sign`), sale, disclosure, cancellation and refund, dispute, later evidence, and what "settled" means without the person's own signature each have their v1 form. The command reference lists the x-deal-v1 verbs.
- **The x-deal-v0 procedures move, unchanged, to `LEGACY-X-DEAL-V0.md`.** It covers finishing an x-deal-v0 deal already open. Cancel-by date and sale threads are there only.
- **The demo is a two-party x-deal-v1 purchase** (`demo/lamp`, `scripts/run-demo.sh`). It needs no capsule-engine install: its admission decisions are the engine's real output. The Go tests run it.
- The `--deal` help of `deal check`, `deal note`, `deal report` and `deal settlement` names `deal offer` and `deal receive` as where a deal id comes from.

### Changed: `capsulectl deal standard-history staple` builds `history_card/2` only (#626)

- Offer staples carry `history_card/2` only: the profile's History card as a sampled chain of its cadence checkpoints, with no deal counts, at any length (`Cadence.HistoryCard2`, #690). `--derivation` stays, with `history_card/2` as its default and only value. `history_card/1` and `standard_history/1` are refused with the reason, because they are no longer stapled, and the standard card stays behind a signed ask (`deal respond`, unchanged). `--deal` is removed, and a staple no longer seals an answered record. The output keeps its shape, `derivation` plus `staple` (`request`, `reply`), with no `deal_id`. This requires evidencebook at b09f2037 (#690).
- A caller passing `--derivation history_card/1` or `standard_history/1`, or `--deal`, must drop them.

- x-deal-v1 report copies take a fourth audience, `audit`, for an outside reader who is not a
  party (evidencebook#1058): the counterparty copy's rows with no witness evidence (no
  witnesses, no referee, every relied-on time `null`), and the offer only when it names no
  `ask`. `xdealv1.VerifyReport` refuses an audit report that carries a witness, a referee or a
  witnessed time; `VerifyReportBundle` accepts audit copies and refuses a full one or one carrying an offer
  that names an `ask`.

### Fixed: `deal settle` and `deal perform` take the check id `deal check` prints (#626)

On an x-deal-v1 deal, `deal check` prints a `check_id`, but `--check` on `deal settle` and `deal perform` took only the check record's digest, which no command prints. So a person could not pay or act on a v1 deal. `--check` now takes the printed `check_id`, or the digest as before. Found in the hand run before the default flip (#749).

### Added: `capsulectl deal check` and `deal note --kind approval` on an x-deal-v1 deal (#626, B1b part 2)

- `deal check` on an x-deal-v1 deal runs the same check as on an x-deal-v0 deal, with the same card, rules and materiality, over the deal's local steps. It seals the x-deal-v1 journal `check` (with a fresh nonce) and its `verdict`, and on a pass the automatic `standing_intent` approval, each with the deal's id. An act relying on that approval is not relied on until the person's signatures x-deal-v1 §8 lists are held. A check's companion, the payee's fingerprint, stays a local step: an x-deal-v1 `counterparty_profile` record has no member for it.
- A pay check on an x-deal-v1 deal records `payment_ref`, the reference fixed before paying that the payment will be made under (a Lightning payment hash, an ACP order id, the x402 authorization nonce), and is refused without one: the payer leg cites the check that recorded it. `payment_ref` on any other check is refused, and so is an `offer` check (an offer on an x-deal-v1 deal is `deal offer`). An x-deal-v0 deal refuses `payment_ref`.
- The pinned rules checker reads an x-deal-v0-shaped record of the check, rebuilt in memory from the local step and never stored, so the same input gives the same rules input on both versions.
- `deal note --kind approval` on an x-deal-v1 deal needs `--shown-card` for the user's (or the agent card's) answer to a check, so every such approval carries the card commitment the authorization reads. A `confirm_limits` approval answers an intent and keeps its `--said`.
- A check refuses when the deal's journal holds a record carrying the deal's id, of a kind these verbs write, that no local step names, since such a record would reach the authorization but not the card. The authorization reads the deal's own records and those bound to it, so an unbound record of another deal reaches neither. The refusal says the deal can no longer be checked and a new deal starts over.
- An x-deal-v1 deal's disclosures count in the cross-deal counterparty memory as an x-deal-v0 deal's do, under the same rule: only what was told with authority counts as told.

### Added: an x-deal-v1 payer settle record states the buyer's `counterparty_class` (#1349)

- An x-deal-v1 payer `settle` record of a payment may carry SH §7's `counterparty_class` (`person_agent`, `business_agent` or `shop_preauth`) as a top-level member of the record, beside the block and the body: the buyer's own statement of how it paid. The schema refuses it on any other record (a payee leg, a refund, a remedy, a superseding leg, another type) and with any other value. A producer that cannot tell leaves it out, as every payment command does today.
- The status value's `counterparty_kind`, and the report's `rests_on.counterparty_kind`, are the class the one record that states it gives: read from the buyer's book only (the holder's own when it is the buyer, the counterparty's counted prefix when it is the seller) by record digest, and null when none does or two or more records (by record digest) do, whatever classes they state. A `/5` card built from a deal that states `shop_preauth` counts it in `shop_preauth.count`; a deal that states none stays in `class_missing.count` and is still counted.
- `xdealv1.Record.CounterpartyClass`, `xdealv1.ClassPersonAgent`, `xdealv1.ClassBusinessAgent`, `xdealv1.ClassShopPreauth`, `xdealv1.ValidCounterpartyClass` and `deal.SettleIn.CounterpartyClass` (sealed on the buyer's payer leg when the payment rail reports it; a second statement in the deal book is refused). Go, Rust and Python replay the same record and status vectors (`testdata/deal-v1/records/settle-counterparty-class.json`, `testdata/deal-v1/status/vectors.json`). The test-only hook that gave a `/5` test a class is removed.

### Changed: x-deal-v1 is the default deal version (#626, B5)

- **New deals are x-deal-v1.** With no `deal set-version`, `deal offer` starts a deal, and `deal init` makes a new store in the layout x-deal-v1 needs.
- **x-deal-v0 is the legacy version.** It is frozen and kept only for a counterparty that runs x-deal-v0 alone, and will be removed once those have moved (evidencebook#656). `deal set-version x-deal-v0` selects it.
  - Without it, `deal open` and `deal sale new`, which start an x-deal-v0 deal or sale, refuse and say so. A buyer's thread of an x-deal-v0 sale already open (`deal open --sale`) follows the sale's version. On x-deal-v1, a sale to several buyers is one offer from each buyer, one agreement, and `deal offer decline` to the others.
- **Deals already open keep their version.** An x-deal-v0 deal finishes under x-deal-v0, and its report, export and bundle read as before.
- **An older store is never moved silently.** `deal offer` on it says to run `deal set-version x-deal-v1 --migrate` once (one-way; a backup is kept), and open deals keep working after the move.
- **The History card given on a signed ask** (`deal standard-history card`) now counts x-deal-v1 deals by default (`standard_history/5`, evidencebook#996). `standard_history/1` still counts your x-deal-v0 deals when you ask for it by name, and the card says so when the store holds any. On an older store that holds no x-deal-v1 deal, it names both ways on. The stapled card on offers is unchanged (`history_card/2`).
- **The canary keeps ticking.** `deal canary run`'s scripted deal is an x-deal-v0 purchase, so a canary profile with no version setting is set to x-deal-v0 on its next run, which says so.
- **The deal skill's demo and the repository's check scripts** set x-deal-v0 until they move to x-deal-v1.

### Added: `deal list` shows x-deal-v1 deals (#626, B4a)

- **The plain line** keeps v0's columns: kind `deal`; the opened time is the offer's; the last record time is your deal book's last record's (the offer's before the book opens); the counterparty column shows the first 16 characters of the counterparty's key (v0's shows the payee fingerprint); the log id is empty until your book opens.
- **The state:**
  - before your book opens, it is the deal's stored state: `offered`, `offer_received`, `agreeing`, `declined` or `cancelled`;
  - once it opens, it is computed now, and never sealed: `settled` or `open`, as a report says, or `not_checkpointed` while your book has records after its last checkpoint;
  - any other failure is an error, not a state.
- **Notes under the table** (on stderr, so the tab-separated lines stay a table), and in `--json` as `settled_note` and `checkpoint_note`:
  - beside `settled`: "settled: computed from the agent's records; no act carries the person's own signature yet (agent-action-capsule#627)";
  - beside `not_checkpointed`: "the next cadence tick covers it (about every <interval>), then list again".
- **Listing writes nothing.**
- **`--json`** adds `version`, `side`, `role`, `counterparty_key`, `outcome_as_of` (when the state was computed), and the offer's item.
  - The amount is given only when the offer has exactly one payment row; otherwise it is null, with `payment_rows`.
  - The summary line says "counterparty: no name recorded (key only)".
  - An x-deal-v1 deal has no `say` line yet (evidencebook#732).
- **`--since` / `--until`** list an x-deal-v1 deal when any of its records falls in the range, with its state now, and say so in `x_deal_v1_note`. Such deals are not yet in the range's totals or its disclosures (evidencebook#732).

### Added: `capsulectl deal note` on an x-deal-v1 deal (#626, B1b part 1)

- An x-deal-v1 deal keeps a local list of its plain steps, in the form an x-deal-v0 deal folds, and `deal note` runs the same note code over it. It seals the x-deal-v1 journal record of the same body: `intent`, `message`, `claim`, `evidence`, `change` (as `detail_change`), `disclosure`, and the agent moves (`searched`, `options`, `recommended`, `chose`, `couldnt`, as `agent_move`). Each record carries `deal_id` where the profile puts it.
- The first intent note opens the deal. `--input` is the intent, and the new `--opening FILE` gives the deal's type, an optional channel, who and recourse; the terms are the offer's, and the party role is the deal's own side.
- A step whose journal append fails is withdrawn, so a retry records it once. A step left by a process that stopped between its local event and its journal record is finished by the next `deal` command that loads the deal.
- Note kinds with no x-deal-v1 form refuse and name the verb that records them, or the one that will: `act`, `payment_received` and `delivered` (`deal perform` and `deal settle`, not yet available), `dispute` (`deal dispute`), `ruling`, and `acceptance` and `platform_approval` (`deal sale ...`). `approval` is not available yet: an approval answers a check, and `deal check` serves x-deal-v1 deals in part 2.
- The plain values stay on this device: the local list never leaves the store, and a copy or share carries only the journal's records, with their commitments. The cross-deal counterparty memory reads x-deal-v1 deals' steps too.
- `deal check` and `deal note --kind approval` on an x-deal-v1 deal follow in part 2.
- Each record is checked as an x-deal-v0 step is before it is stored, including the profile's privacy and wording scans. A seller's opening gets the representation defaults a seller's `deal open` gets. A seller agent's claim carries its authority in its own journal body. An email whose sender check cannot reach DNS is refused, not held for the tick.

### Added: `deal offer decline` on an x-deal-v1 offer (#626, B3)

- `deal offer decline OFFER_DIGEST [--reason not_selected|other] [--out FILE]` declines an x-deal-v1 offer sent to your key. It seals a decline in your journal and writes the file to send back to the offer's sender, who reads the deal as declined on `deal receive`.
- **What it accepts:**
  - only an offer whose `to` is your key, since a decline is signed by the key the offer was sent to;
  - not your own offer (`deal offer cancel` withdraws that), not an open offer, and not one sent to another key;
  - once per offer, whatever the reason, and never once you agreed to it. An agreeing run that stopped before sealing anything does not count as agreeing.
- **An agreement and a decline exclude each other:** `deal agree` refuses an offer whose decline is under way, and a decline re-run never overtakes an agreement.
- A stopped decline finishes on its re-run.
- **A sale to several buyers on x-deal-v1:** each buyer sends the seller an offer, and the seller agrees to one and declines the others as `not_selected`.
- To decline a held evidence request, use `deal decline`.

### Added: `capsulectl deal perform` and `deal statement` on an x-deal-v1 deal (#626, B2 part 1)

- `deal perform --deal ID --check DIGEST --act ACT --observed HOW --out FILE` seals a perform record in your deal book and writes the file to send to `--out` (required, so the output can list the person's signatures), which the other side counts with `deal receive`.
  - The act rests on your passing commit check. It is sealed only when that check's verdict has its approval, no detail changed since, and the approval has authorized no other act (`xdealv1.CheckActs`, run on the finished record).
  - Your first act is refused until you hold the other side's stamp proof on its agreement (`deal receive` brings it); run `deal perform` again then. If the other side runs no stamping, the act is sealed and the output says no stamp proof came.
  - The output lists the record digests the person must sign with their own key (`person_signature: missing`). Until those signatures are held, no one should rely on this act. The person cannot add them yet: where they travel is still being defined (agent-action-capsule#627).
- Flags:
  - `--statement row=value[:remedy]` (repeatable) says how a row went.
  - `--mark NAME` names the offer's named record this act is.
  - `--remedy-row ROW` makes the act a remedy for that row.
- `deal statement --deal ID --statement row=value ...` seals a statement record. A statement can be sent at any time: it does not wait for the other side's stamp proof, and it needs no check.
- Run again with the same flags, either command rewrites the same file and seals nothing new. A statement that repeats an older one after a different one is sealed again, since a row reads the side's latest. An `--out` that already exists is refused for a new record.
- An act is recorded as a local step after it is sealed, so the next `deal check`'s spend so far and used approvals count it. A run that stops in between is finished by the next `deal check` or `deal perform`, once.
- `deal agree` now stamps on the offerer's side too, and its file carries the stamp proof. So a first act on either side is never left waiting on an offerer that has not acted (PROFILE §8).

### Added: `deal report --bundle` on an x-deal-v1 deal (#626, B4c)

- `deal report --deal ID --bundle FILE` writes your deal book's Evidence Bundle, for `capsulectl verify --bundle`. It covers every record of your book at the checkpoint the report rests on, with their payloads.
- The sealed report travels beside the book, in `x-deal-report/v0`, with `x-deal-v1` naming it and carrying the records its rows rely on, the other side's included.
- An adjudicator's bundle lists no rows and carries no offer record: the signed offer is sent beside it.
- The bundle is checked as a reader checks it before it is written.
- Making it writes nothing to your book: no disclosure record goes into an x-deal-v1 book.
- With `--share counterparty|adjudicator --to NAME`, the bundle is a disclose act, as for `--out`: checked to contain none of the plain values kept only on this device, then put on record (the records it carries and the digest of the exact file), then written.
- **What a shared bundle discloses:** every record of your deal book with its contents, which is what you signed, and the other side's records your report's rows rely on, which is what it sent you, up to the report's checkpoint. For a counterparty that is the deal's own exchange; an adjudicator's copy carries no offer record, and the signed offer is sent beside it. Your own notes (intent, opening) are never in a book, so never in a bundle: none of your plain values (your words, your limits, the counterparty's details) is in any bundle, its payloads included.
- `--out` and `--bundle` are one or the other.
- `deal export` on an x-deal-v1 deal points at `--bundle`.
- capsulectl-deal now needs capsule-cli v0.1.0-rc47, whose `verify --bundle` finds an x-deal-v1 deal's last step through its disclosed header (capsule-cli#605).

### Added: shared copies of an x-deal-v1 report (#626, B4b part 2)

- `deal report --deal ID --share counterparty|adjudicator --to NAME --out FILE` writes a copy of the report for someone else.
- An adjudicator's copy:
  - is only for a deal whose agreement names an adjudicator;
  - names `--to` as its referee. `--to` is a label for who it is for; the copy is recorded for the adjudicator key the agreement names;
  - lists no rows, and carries no agent claims (an x-deal-v1 report has no claim fields).
- As for an x-deal-v0 copy, the copy is a disclose act:
  1. its exact bytes are checked to contain none of the plain values kept only on this device (your words, your limits, the counterparty's details);
  2. the bytes are written to a temporary file beside `--out`, whose folder must take a hard link;
  3. it is put on record: the audience, the recipient and the digest of the exact file;
  4. only then is it linked into place, which never writes over another file.
- A refused copy writes and records nothing, and so does an existing `--out`, a folder that cannot be written to, or one on a drive without hard links. If the final link or the folder's sync fails after the copy is put on record, the error says what is on record and what is on disk.

### Added: `capsulectl deal report` on an x-deal-v1 deal (#626, B4b part 1)

- `deal report --deal ID` on an x-deal-v1 deal prints your own copy of the deal's report: each row's status as computed now from what you hold, whether the deal is settled, and what it rests on (PROFILE §10). It counts the other side's records you have received; the other side may hold different records and see a different status. Printing seals and writes nothing.
- Beside the report, `settled_note` says that no act on the deal carries the person's own signature yet (the format is still being defined: agent-action-capsule#627), so "settled" is computed from the agent's records, which the person has not signed. evidencebook#729 replaces this with a check per act.
- `--out FILE` also seals the report, standalone and appended to no book, and writes it with its signature to that new file. The sealed report verifies against the deal's agreement, and it must be made with the profile you agreed with.
- A book with records after its last checkpoint has no report yet: the next cadence tick covers it (about every cadence interval, 5 minutes by default; `deal tick` runs one once it is due), then run `deal report` again. A deal with no agreement of yours recorded yet names `deal agree`.
- `--html`, `--email`, `--from-bundle`, `--directory` and `--include-agent-claims` do not apply.
- `deal close` and `deal terms-result` on an x-deal-v1 deal now add "See `deal report`".

### Changed: `capsulectl deal settle --sent` asks a payment's check again before money leaves (#718)

- Two pay checks that each passed before either payment left could, together, go over a limit only one of them fits.
- `deal settle --sent` on a payment (not a refund) now runs the check's own evaluation again before the money leaves.
- With a rules checker configured, the checker runs again too. Its history holds every payment counted from the moment it was sent, on this deal and every other x-deal-v1 deal. Without one, only the check's own evaluation is asked again, and that does not count earlier payments.
- The send is refused, and nothing is sealed, when:
  - your check now pauses or fails where it passed;
  - your rules now escalate or deny where they allowed;
  - a rule now fails that did not before.

  Run `deal check` again. When your rules checker cannot answer, nothing is sent until it answers. A check you approved while the rules could not be checked still sends while they cannot.
- A payment that failed does not count toward your limits. Its check stays used, so a retry needs a new `deal check`.

### Added: `capsulectl deal settle` on an x-deal-v1 deal (#626, B2 part 2)

- `deal settle` seals a payment leg in your deal book and writes the file to send to `--out`, which the other side counts with `deal receive`. The leg (payer or payee), its terms (the offer as sent) and its amount come from the deal and your check. The settlement member is checked with AAC's structure check before anything is sealed.
- A payment you make takes two calls.
  - `deal settle --sent --check DIGEST`, before you hand the payment to the rail. It checks, on the leg as it will be sealed, that your first act has the other side's stamp proof, that the check's approval holds, and the approved amount, so a payment they would refuse never leaves. It then counts the amount toward your limits and seals a "payment sent" evidence record in your journal.
  - `deal settle --check DIGEST --status settled|failed --out FILE`, when the rail answers. It seals the one payer leg, bound to what was sent: the amount, the refund target and the whole reference. On x402 and the other types whose reference is known only after paying, `--payment-ref` names the rail's own reference. A re-run with other inputs is refused.
  - While the rail still says pending, nothing more is sealed. While a payment is in flight, no record that changes the deal's details can be sealed, so the payment already sent stays authorized.
  - A failed payment counts no spend and uses up its check: to try again, run `deal check` for a new one. If the rail's answer is lost, look the payment up on the rail by the reference `--sent` printed, then run `--status`.
- References:
  - `--payment-ref-type` and `--payment-ref` name the payment's reference, with the type's qualifiers (`--payment-ref-network` for x402, and so on).
  - On `ln.payment_hash`, `bolt12.invoice_payment_hash`, `acp.order_id` and `ucp.order_id`, the payer leg's reference is the check's `payment_ref`.
  - On x402, the leg carries the transaction, and the link from it to the checked nonce is the payer's claim unless a verifier reads it on chain.
- What you received is a payee leg: `--received` and `--receive-fee` (0 when none was taken), `--status pending|settled|failed`, and `--supersedes` for a later observation.
- A refund (once a refund leg is in a book, the report no longer matches that row's payment legs against each other, the payment's included: a refund needs its own terms, which are not defined yet):
  - It is a leg with `--reverses` naming a leg of your own book: the seller's payer leg on its cancel check, and the buyer's refund received.
  - The buyer's refund received returns what was received once, when settled, and never more than the payment counted.
  - A failed payment cannot be refunded. A second refund of a leg is refused while another is in flight or done, and a failed refund leaves the leg free to refund again.
- The rules checker's history now counts x-deal-v1 acts: a payment from its send, and a perform. Each is read as the x-deal-v0-shaped record of its own deal.

### Added: `deal settlement` on an x-deal-v1 deal (#626, B4d)

- `deal settlement --deal ID` on an x-deal-v1 deal prints, for each row whose owed is an amount, in the offer's order:
  - `report_check`: the report row's verdict (`passed`, `failed`, `not_run`, `not_recomputed`);
  - `payment.check`: the payment check on the legs, as the library reads your records now (`pass` or `fail`, or `""` with a `reason` when the check ran without a verdict, such as legs not yet agreed or several payments; with `checked_over`, and, when present, `excluded` and the derived settlement);
  - or `not_run`, when the check did not run, with a plain `not_run_note`:
    - `no_offer_pair`: this store holds the offer but not its signed copy, so the payment check cannot run here; receive the offer file again (`deal receive`) to keep it;
    - `no_acceptor_key`: your agreement names no key for the other side (it keeps no signed records of its own), so the payment check cannot run on this deal;
    - `not_recomputed`: the row is not recomputed, as its verdict says.
- `rows_state` says whether the rows are listed. Before the deal starts, `rows_note` says so instead of an empty list.
- Nothing is computed in the plugin, and nothing is written.
- The output carries `settled_note`: no act carries the person's own signature yet.
- v0's `--leg`, `--object`, `--payer-key` and `--payee-key` are refused: a v1 deal reads the other side's legs from the records you have received.
- A deal whose book has not opened names `deal agree`.
- The checkpoint message of `deal report`, `deal list` and `deal settlement` now ends "then run the command again".

### Fixed: on x-deal-v1, an answer that was not applied authorizes nothing (#790)

- `deal perform` and `deal settle --sent` refuse a check whose answer `deal note --kind approval` marked not applied: a later check or a changed detail came first, or the check was already answered. The refusal says to check again and seal the user's answer to the new check. x-deal-v0 already refused this.

### Fixed: `deal verify` on a fresh deal profile, and a sent offer file (#1128)

- **The bug.** After `deal init` and one `deal offer`, `deal verify` listed every log entry as failed ("the artifact store holds no record for this entry") and ended with a generic failure, and `verify --capsule` called the file `deal offer` writes "neither shape".
- **The fix.** `deal verify --capsule FILE` checks the file (the one `deal offer`, `deal offer decline` or `deal offer cancel` writes) offline, as `deal receive` does, and prints `verified`, `sent` (offer, decline or cancellation), `record_type`, `deal_id`, `signer` and a `note` (it does not say the other side has seen or agreed to it). `deal verify` with no input on a deal profile now says what checks a deal (`deal report --deal ID --bundle FILE`, then `deal verify --bundle FILE`) instead of running a check a deal profile cannot pass.

### Changed (docs): the disclosure pack profile's section 6 states the shown-log exception

A signed asker's `policy_declined` of a counterparty-only answer can read `MISMATCH`, where the rest of section 6 holds, when it shows a responder-signed record naming it in the log that answered and states that its carriage authenticated the request, and no budget of either signed tier could explain the refusal; that rests on the asker's own statement, which no third party can check. The section also states the carriage rule the checker applies to every signed-tier `MISMATCH` ([capsule-evidence#829](https://github.com/action-state-group/capsule-evidence/issues/829)). The shared vectors follow capsule-evidence. ([#1574](https://github.com/action-state-group/evidencebook/issues/1574))

- A derivation's field-path member name may hold `-` after its first character, so a pack can declare a member such as `x-mesh-poc-v1` instead of its whole parent object. The store pin moves to capsule-evidence `eb3cc558`. A holder on an earlier version refuses a definition with such a path, and the Plan IR's dataset-plan paths do not allow `-` (evidencebook#1540).

### Changed (capsulectl): `history_segments: peers` is read as `counterparties`

`book respond --policy` with `peers` now serves record, exchange and correlation subjects only to a counterparty of every record the subject names. A requester answered before under `peers` is refused, and `book doctor` says the setting was narrowed. ([#1533](https://github.com/action-state-group/evidencebook/issues/1533))

### Changed: a bundle whose strict verdict is `invalid` is not Verified

- Verification display (`spec/verification-display-v0.md` sections 1 and 6.2): a bundle whose strict verdict is `invalid` is not Verified, so its page draws the refusal. One exception: when the only failure is records that claim no log position, the page shows them and its banner reads incomplete instead of failed (agent-action-capsule#913).

### Changed: `Book.Doctor`'s probe asks `history_card/2` (evidencebook#1011)

- With `DoctorOptions.Probe`, `Doctor` asks the node's own responder for checkpoints, then
  `history_card/2` (the sampled card), and verifies the card as a requester does; it no longer asks
  `history_card/1`, which is retired as an asked form. The
  `probe_history_card` finding keeps its name and names the form it asked. `Respond` still answers
  `history_card/1`.
- The doctor's `checkpoint`, `stranger_view` and `unsupported` findings, the disclosure policy's
  settings rows and the guide now list `history_card/2` among what a stranger is answered, as
  `Respond` already did.

- Disclosure pack profile v0 (`disclosure-pack/0`): the profile text, the JSON Schema of the `policy` member and shared vectors under `testdata/disclosure-pack/`. Nothing reads or enforces it yet (#1138).

### Added (go): the disclosure pack profile v0

The Go store reads and writes the `disclosure-pack/0` member of a signed `disclosure-policy/0` file under [the profile](https://github.com/action-state-group/evidencebook/blob/main/docs/disclosure-pack-profile-v0.md), and `PolicyCheck` checks a refusal against the policy retained when the request was made. A member a host supplies is not enforced yet ([capsule-evidence#789](https://github.com/action-state-group/capsule-evidence/issues/789)). ([#1138](https://github.com/action-state-group/evidencebook/issues/1138))

### Changed (go): `history_segments: peers` is read as `counterparties`

Record, exchange and correlation bodies go only to a counterparty of every record the subject names; a requester the transport authenticated that is not one, answered before under `peers`, is now refused. `Book.Doctor` says the setting was narrowed. The Rust and Python stores still answer `peers` as before. ([#1138](https://github.com/action-state-group/evidencebook/issues/1138))

### Added (go): the `amends`, `disputes` and `resolves` link types

The record header schema admits them and the package exports `Amends`, `Disputes` and `Resolves`, from the capsule-evidence pin ([capsule-evidence#765](https://github.com/action-state-group/capsule-evidence/issues/765)).

### Changed: the report's Result-root gate is agent-action-capsule's (#1237)

- `report` decides which Result a page is rooted on with agent-action-capsule's gate (`evidenceresult.RootOf`, and `evidenceresult.CarriesResult` for a carried receipt's root profile) instead of its own copy, and keeps its own refusal wording. The gate reads only records whose identity verified and members whose disclosure matched, so a diagnostic page is no longer built from a Result whose disclosure does not match its commitment, or whose root record does not verify, and a mismatched member on another record no longer counts as a second Result. A root whose Result statement is missing while another record carries a second Result is refused for the second Result. `report/go.mod` requires agent-action-capsule go at 44756b77 (agent-action-capsule#755). `capsulectl book report build` takes this once capsulectl's `report` pin moves past this change.

### Added: capsulectl-book `record append adjudication` puts blind re-grade rows in a book for a report's calendar (#1283)

- `capsulectl book record append adjudication --at <rated_at> --report-digest <capsule id> --rating-capsule-id <capsule id> --pack P` seals one `adjudication` record, signed as a `producer_claim` and dated by the rating's `rated_at` (the re-grade day, not the day the case was judged): a calendar index of a `human-rating/v1` capsule this profile publishes, rating a judged report it publishes (each found in the book, any of its windows, or a case book). The statement is `report_digest`, `rating_capsule_id`, `pack` and `agreement`, which the append works out itself: `concur` when the rating's `label` equals the report's `verdict`, `differs` when it does not, sealed only when both are `met` or `not_met` (any other pair is neither agreement nor disagreement and is refused); `--agreement` is refused. It carries no rater, label or verdict member; its `agreement` says whether the label equals the verdict, so a bundle citing the row discloses that one bit with the day, the pack and the two digests. The append reads both capsules' retained bodies and refuses, sealing no row, unless the rating is a blind `human-rating/v1` with a `rater_ref` whose `rated_case` digest is `--report-digest` and whose `rated_at` is `--at`, and the report states a verdict; a withheld or purged body refuses it; each id must be 64 lowercase hex, and `--pack` is required. A repeat adds nothing (also after a window roll) and returns the row already sealed without re-checking the capsules; two ratings of one report are two rows. The record types are closed to `daily_run`, `case` and `adjudication`.
- `book result build --plan` cites the `adjudication` rows its dataset selects, as it does `daily_run` and `case` rows, so a bundle rooted on the Result discloses them.

### Changed (breaking): capsulectl-book `record append daily-run` and `record append case` require `--pack` (#1284)

- `capsulectl book record append daily-run` and `book record append case` now require `--pack`, as `book record append adjudication` already does. A missing, empty or blank `--pack` is refused with `--pack is required: the pack the row belongs to; a pack-filtered dataset plan refuses a row without statement.pack`, and nothing is sealed. A hand-typed call or script that omits `--pack` now gets this refusal; evidencebook-skills' calendar scripts already pass it. The `record append` entry of #1217 shows `[--pack P]`, as it shipped in capsulectl/v0.1.4; both verbs now take `--pack P`, and their `--help` says it is required.
- Why: a row without `statement.pack` made every pack-filtered dataset plan whose days include that row's day refuse as a whole, so one such row stopped a report's calendar (#1284).
- The pack is sealed as given; only a blank one is refused. Repeating a row sealed with a non-blank pack still returns that row. Repeating a row sealed earlier with a blank pack (`statement.pack` of `" "`) is now refused.
- Not repaired: rows already sealed without `statement.pack` stay in the book (records are signed), so a pack-filtered plan whose days include one is still refused.

### Changed: `capsulectl book` help calls the re-grade blind, not human (#1315)

- The `record` line of `capsulectl book --help` now ends "a blind re-grade" instead of "a human re-grade". In `book record append --help`, the `adjudication` line now says the judged report "was blind re-graded" instead of "a person re-graded", and `book record append adjudication --help` says the row seals "one blind re-grade" and is put "on the re-grade day" instead of "one human re-grade" and "the day the person re-graded". The re-grade's rater is whoever the user designates, as the report pages' "blind check" wording says. The rating's schema id `human-rating/v1` is unchanged.

### Added: capsulectl-book `record append rows` writes many calendar rows in one call (#1438)

- `capsulectl book record append rows [--file <path>]` appends many daily-run, case and adjudication rows in one call: JSON Lines, one object per line of `--file` (or standard input), with `type` (`daily-run`, `case` or `adjudication`), `at`, and the row's flags by name, underscores for hyphens (`case_id` for `--case-id`). daily-run: `pack`, `judgment`; case: `pack`, `verdict`, `requirement`, `case_id`; adjudication: `pack`, `report_digest`, `rating_capsule_id`. Each row is checked and sealed exactly as its single-row verb would, and the same row again adds nothing. The result is one JSON object, `rows`, with a receipt (`record_type`, `event_time_claim`, `record_id`, `seq`, `book_id`, `already_recorded`) for each row in input order.
- Every line is checked before the first row is written, including an adjudication's capsules, so a refused line (an unknown member, a member the type does not take, a missing pack, a future time, input over 12 MiB) writes nothing and the error names the line. The book is opened and its held rows read once for the whole call, and the checkpoint is checked once, also when every row was already recorded, so a run that died before its checkpoint is repaired by running it again. If a row fails after others were written, the exit is non-zero and the result lists the rows written and the line that failed; run the same input again to finish. In a test over 300 rows, 300 single calls took about 17 s in process against about 0.6 s for one `rows` call.

- capsulectl's pages are drawn by capsule-viewer `go/v0.34.0`. A deal receipt names both wording packs in one **Words** row under "About this file" and calls the offer's `pack_digest` "The pack the offer cites" (it no longer says "terms pack"). A page for a log that no witness receipt covers now reads `incomplete`, "No outside witness has vouched for this log", never `verified` (#1441, #1429).

- `report/`: takes capsule-viewer `go/v0.35.0` (it supersedes the `v0.33.0` pin of an earlier entry; the page now reads
  `applicability_as_of`). A report that checks out but whose log no outside witness has vouched for reads `Incomplete`,
  "No outside witness has vouched for this log", never "verified" (AAC verification-display-v0 6.2). The unread browser
  snapshots beside the committed report pages are removed.

### Changed: x-deal-v0 gains the rule `unattributed_pick` and a checker finding member `matched_capsule_id` (evidencebook#1469, capsule-engine#375)

- `unattributed_pick` is a pick the record does not show the user naming, on a check whose host does not know who picked. It joins the built-in rule table that `ruleset_digest` covers, so the digest of every new check changes; the profile's fixtures are regenerated. `capsulectl`'s `deal check` writes it in a following release of that module.
- `external-check-result/v0` findings take an optional, local-only `matched_capsule_id`, included only when the caller asks for it: the earlier record a repeat in another deal matched. It is never sealed, put in the reason or copied to a counterparty.

- The Goose example names no placeholder website on a card and tells the agent what `open_rows`,
  `reconcile: null` and `asked_item` mean (evidencebook#1470).
- Release · Tag dispatches publishers with the full tag ref, so a branch named like the tag cannot take the run
  (evidencebook#1476).

- capsulectl deal: the card and the report give one answer to who named an attribute, decided once when the check is sealed. A value only the user's own words contain reads "I have no record that you named …", never as the agent's pick or as asked for. A check sealed earlier keeps the attribution it recorded (#1473).
- capsulectl deal: the pick on the card reads "I picked …, which you didn't name" with no generic "item" label, and a first-time seller is said beside the pick when the rules asked (#953).
- capsulectl deal: when the pinned `guard check` reports the earlier act a repeat matched, the check output names the user's own earlier deal in `rules_matched_deal`; it is never sealed or shared (#1474).

### Changed: codes and wording of `Store.Admit` refusals (#1487)

- Package `deal`: `Store.Admit`'s refusal of a capsule-engine output another admit already carries now has the code `CodeAdmitOutputReused` (`"admit-output-reused"`), with that admit's digest in `Args`. Its `Reason` now reads: "this capsule-engine output is already used by admit …, and an output can admit one deal only: run `capsule-engine admission evaluate --admit FILE` again for this deal". A caller that matched the old text should match the code instead.
- The refusal of a second decision for a deal (`CodeAdmitAgain`) now reads: "…, and a deal has only one; Store.Agree uses that one. To decide again, start a new deal".

- **capsulectl deal**: dates read month-first. A card's not-asked reason and its
  "Saying yes also agrees to" line say a date term as "Oct 5, 2026", and `deal report`'s `row_notes` say a window's end as
  "Nov 4, 2026, 23:59 UTC". The terms and the report's `window_end` are unchanged
  The not-asked reason now reads
  "you asked for X, but this is Y" (evidencebook#1495).
- The wording pack gains `card.terms.date.*` (five date conditions). A pinned pack that
  lacks them falls back to the built-in pack with a notice, as for every added key.

- The Personal-Agent History Basic profile, its History frame table and pack, vector set, generator and test moved here from agent-action-capsule ([#1502](https://github.com/action-state-group/evidencebook/issues/1502)): `spec/personal-agent-history-profile-v0.md` and `testdata/personal-history-basic-v0/` (23 cases, byte for byte). CI, the third-party verifier guide and its cleanroom script read the local copy.

- Third-party verifier guide: §6.1 now downloads the interop profile at the revision the Personal-Agent History Profile pins, beside §1's copy (#1504).

- The Basic History profile (`spec/personal-agent-history-profile-v0.md`) names ER
  (`draft-mih-agent-evidence-request`) -01 as posted, the revision its pinned interop profile uses,
  instead of -00. §7 no longer asks for lifecycle statements with an `exchange` subject, which under
  -01 names only the requester's own half; it names the subjects that can hold them and leaves their
  evaluation to the interop profile (evidencebook#1508).

- The Basic History profile's correlation rule (`spec/personal-agent-history-profile-v0.md`) follows ER
  (`draft-mih-agent-evidence-request`) -01 §3.1.1: a record's `subject_ref` is always a correlation
  member, the profile designates `correlation.exchange_id` as an equivalent one, and a record is in a
  correlation answer when the whole value of either is the identifier. A host gives the deal's reference
  to every step of the deal. Under a steps-only rule, as `capsulectl deal` follows for the reports,
  Results, shares, compositions and rules records it seals, it gives it to no record about the deal. A
  deal with a step sealed without the reference is not eligible for a Basic level History. What
  capsulectl seals does not change: the steps of an x-deal-v1 deal already carry the deal id in
  `subject_ref` (evidencebook#1513).

- **`capsulectl book case publish --person` creates a case book** (evidencebook#1514): when the
  profile holds no book for `--case`, publish writes the same first record backfill writes, committing
  the source's id for the person, then the Capsule. A case book no longer needs agent-host rows to
  import. Without `--person` a missing book is still refused, and the refusal names both ways to create
  it; on an existing book `--person` must be the person the book commits. A case whose source names no
  person is still created only by `backfill run --case-books`.
  `book case publish` also refuses a request whose provenance_mode is `backfilled` where no row has
  been imported into the case book.

The deal profile's personal-data scan no longer refuses a record for digits inside a prefixed digest: `sha256-` or `sha256:` and 64 lowercase hex digits, as in `local-gguf/sha256-<hex>`, are not read as a raw phone number. A phone number beside such a digest is still refused (evidencebook#1515).

- `capsulectl book`: a process that waited for the case shelf's lock now reads what the other
  process wrote, instead of failing with "the artifact store holds none of its originals"
  (evidencebook#1516).
- `book case publish`, with or without `--backfilled`, refuses a `backfilled` request unless its
  `import_batch` and `imported_at` are those of an import record of the case book that imported
  rows (evidencebook#1517).
- `book result build` and `book report derive` over a case book refuse a Result that reads
  backfill-only while the book holds no record whose Capsule is marked `backfilled`
  (evidencebook#1519).

Disclosure pack profile v0 §6: a `policy_declined` no longer reads as `policy_mismatch` unless nothing but policy explains it. Under a `disclosure-pack/0` member it is a mismatch only when the request pins a checkpoint the responder signed, held by the asker and of the log the retained commitment names, and asks for `checkpoints` or a history card. Every other one (a freshness floor, an earlier log, Service History, record bodies) is `NOT_CHECKED`. The shared vectors add each case; `retained.log_id` and `evidence.checkpoints` are new inputs. The checkers follow in capsule-evidence.

### Added: `capsulectl book report check-wording` checks a wording pack before anything is written (#1541)

- `capsulectl book report check-wording --wording FILE --wording-digest HEX` runs the viewer's own check of a wording pack, the one `book report build --wording` runs. It reads only the pack file, needs no profile and writes nothing. An accepted pack prints its digest, its entry count and the viewer version that checked it (`checked_by`), since a newer viewer may refuse it; a refused one exits 2 with the same message `report build` gives.

### Changed

- `report.Build` refuses a producer-selected receipt that holds a record its producer did not sign, or one whose signature cannot be checked because its key is not available, and names the record. It carried both before, so a caller that built such a page now gets an error. `capsulectl book report build --receipts` already refused them. ([#1543](https://github.com/action-state-group/evidencebook/issues/1543))

### Fixed: the Goose example node's notes about a deal no longer name it in `subject_ref` (#1546)

- In the Goose reference (`python/examples/goose`), the notes holding what the user asked, the deal's context, the admission and the intent sealed the deal id as `subject_ref`, so an evidence request for `{"correlation": <deal id>}` on the node book matched them. Under the default share policy they were served to no one. New notes carry the id in their statement only. Notes already sealed keep it, still match such a request and are still read. No package carries the example: update your checkout of it.

- Disclosure pack profile v0 section 7: the mapping lists what the book answers, not what the setting alone asks for, so a book whose responder has no standard-history source (a node loop's `join.sh` makes, answered by `capsulectl book respond`) lists no `standard_history` entry (#1558). The shared vector "loop join.sh default SharePolicy" now reads an empty `identified`; capsule-evidence's reader and its copy of the vectors change in a later release.

Disclosure pack profile v0 §6 and §8: the reading of `policy_declined` applies to every member shape, so members without a profile now raise fewer findings. A `policy_declined` of what their `stranger_safe` lists is a `policy_mismatch` only when the request pins a checkpoint the responder signed, of the log the retained commitment names, and asks for `checkpoints` or a history card; otherwise it is `NOT_CHECKED`. A refusal of record bodies the policy gives no one still reads `MATCH`, their other refusal reasons read as before, and findings already sealed are not rewritten. In the shared vectors, "plugin: policy_declined under evidence-interop/1" changes from `MISMATCH` to `NOT_CHECKED` (evidencebook#1559). The checkers follow in capsule-evidence.

### Changed: the corrected policy check from capsule-evidence (#1568, #1467, #1558)

- The store is pinned at capsule-evidence `a5112f014c33` (capsule-evidence#821). The policy check reads more honest refusals as something other than `policy_mismatch`: a derivation that does not apply to the subject asked reads `MATCH`, and a refusal the asker's own evidence cannot decide (a signed asker's `policy_declined` where only a counterparty is answered or a signed budget is finite; an `exchange` or `correlation` subject resting on the asker's own list) reads `NOT_CHECKED`. Disclosure pack profile section 6 says so.
- **Breaking:** reading an earlier policy lists `standard_history/5` only when the caller says the book answers it (`EarlierDefinitions.StandardHistory`).

### Fixed: capsulectl and the report pages

- `deal check` no longer refuses a payment, a cancellation or any other record of it because the item the agent chose has a name of 24 characters or more (#1067). Counterparty identifiers, phone numbers and email addresses are still refused, and the refusal no longer calls every such hit a counterparty identifier.
- After the user confirms new limits, the line says only what changed: the money limit or the lowest price if it moved, and each action now allowed (#1068).
- A shared copy is no longer refused at random because a record log's id happens to contain a short private number (#1342).
- A new x-deal-v0 receipt page no longer says "limit limit" on the payment row (#1288). A report already sealed keeps what it sealed.
- `deal ruling --help` shows a value for `--decided-by`, and an error from the read-only `deal ruling check` no longer speaks of paying (#1391).
- `book backfill run --case-books`: the pass summary no longer says it retained 0 Tier B Capsules when its cases retained some (#1273).
- A report over case books says what its "imported" mark means: added later from older logs, on the holder's word (#1274).
- The case-set check accepts the holder's checkpoint key in any letter case (#1278).
- The deal skill: a "refusing to seal" error is told to the user, never worked around. After a pause the user said yes to, the agent only names the button; after a no, it asks them to press nothing (#1141).

### Added: `deal respond` answers `standard_history/5` on x-deal-v1 deals (#1589)

- A request for `standard_history/5` over `full_history` now gets the holder's `/5` card in evidence-interop's signed reply, the card `deal standard-history card` derives at the same anchor, so a seller that publishes `/5` can answer. The holder's declaration and answering policy still decide who is answered. A `/5` card is as of the newest checkpoint: a request pinned to an older one, a store in the older layout, no checkpoint yet, or a declaration changed since the last checkpoint is refused with a signed `coverage_unsatisfiable`; a deal whose agreed time is more than 300 seconds later than its first witnessed time cannot be counted, so the request is refused with a signed `no_such_subject` (SH §11.2). With a witness configured, the reply is made only once the anchor and every earlier checkpoint the handover carries have a receipt from the configured witness (a profile joined to a host: the host's, or its own for checkpoints registered before it joined), until then the request is refused with a signed `coverage_unsatisfiable` and the answer's `note` says to ask again after the next `deal tick` (#1594). The first reply to the newest checkpoint keeps its card and the handover it was counted from, and every later reply to that pin carries the same card while it is the newest checkpoint and the declaration and policy are unchanged (`deal standard-history card` for `/5` returns that kept card too), so a witness receipt that arrives or changes afterwards cannot make two signed replies to one pin differ (#1594). `standard_history/3` and `/4` requests are held as before.

### Added: the x-deal-v1 report says what you chose (#1590)

- `deal report` on an x-deal-v1 deal adds `you_chose` to your own copy: one "you chose <label>" line for each answer you gave on a check, in the labels the host showed with the approval (`--shown-options`), else the check's own option label. No counterparty, adjudicator or audit copy carries it.

### Fixed: help and messages (#1591, #1592)

- `deal respond --help` now names `standard_history/5` and has a description line (#1589).
- `deal report --bundle` help no longer says an adjudicator sees all of a deal's records: the adjudicator's copy carries your deal-book records and the records your report relies on but no offer, and the signed offer is sent beside it (#1591).
- `deal offer --out` on a file that already exists is refused in plain words naming the file, before anything is sealed, instead of "operation failed" after a sealed offer (#1592).
- The deal skill says `share.item_name_notice` is spoken verbatim even though the result says `voice: silent`, and marks `deal disclose --share` as x-deal-v0 only, pointing x-deal-v1 deals to `deal report --share ... --bundle` (#1592).

### Added: the deal journal says which of a deal's own steps it lacks (#1582)

- `deal`: `Store.DealJournalView` reports which of a deal's own steps the held journal lacks, and `Store.Authorize` answers "could not check" (`xdealv1.CouldNotCheckError`) when a missing step could change an authorization, or a pick by place has a record the view lacks between its latest readable options step and itself (#1582). It lands in the root module (PR #1593); capsulectl picks it up with the pin bump after the next root release.
- `deal`: two identical steps of one deal no longer lose the second's pending append; `Steps`, `DealJournalView` and authorization now see it (#1597). It lands in the root module (PR #1601).

### Changed: `capsulectl book --help` and `capsulectl deal --help` group commands by verb (capsule-cli#712)

- Both plugins' `--help` list their commands under Check, Record, Ask, Verify, Show, then Expert, with nothing hidden and no empty heading, as the core's `capsulectl --help` does. The groups follow the deal skill's verb table and capsule-cli#713's per-command table. A command whose subcommands serve several verbs is under Expert, and its own help is grouped too: book `result`, `report`, `card` and `case`; deal `checkpoint`, `node`, `window`, `rules-verdict` and `standard-history`. `book remote` is under Expert: the skill has an agent stop and ask a person before asking another party's book. `deal ruling`, which itself seals the ruling, is under Record, and its own help is grouped as well. The deprecated `book list`, `book get` and `book head` are under Expert. Each plugin sets its groups in one place, `internal/{book,deal}/help_groups.go`.
- `capsulectl/go.mod` requires capsule-cli at main 10f1f56d (v0.1.5-0.20261204115303-10f1f56dacb1), which carries the grouping (capsule-cli#715).
- The same capsule-cli brings capsule-cli#708: a refusal of bad input or profile configuration prints its message without the `invalid input or profile configuration: ` prefix (the `exit` code is unchanged). The deal goldens `deal-acts-golden.json`, `deal-journal-golden.json` and `deal-open-golden.json` take the new text.

### Changed (breaking): the root package imports no capsule-engine or deal package (#1282)

- `go list -deps` of `github.com/action-state-group/evidencebook` names no capsule-engine, `deal` or `dealprofile` package, and CI checks it. The engine's front door is package `agentact` (`agentact.RecordAct`, `agentact.EvaluatePack`, `agentact.Options`), which replaces `Book.RecordAct`, `Book.EvaluatePack`, `EvaluateOptions` and `RecordTypeAgentAct` (`agentact.RecordType`) from #895.
- `Book.Append` no longer checks an `agent_act` record's act: that check is `agentact.RecordAct`'s, and `agentact.EvaluatePack` refuses a book holding an act it cannot read with `ErrInvalid` naming the record. A caller that appends an `agent_act` with `Book.Append` directly is no longer checked.
- New: `Book.QueryCommitted` answers as `Query` after committing a record a failed append left stored but pending, under one lock; `agentact.EvaluatePack` reads the acts with it, so an unreadable act left pending is refused rather than sealed past.
- `agentact.RecordAct` checks the act's canonical form, the bytes the book seals, and refuses an act two of whose top-level member names differ only in case (the engine's decoder folds the case of member names, so such an act could read differently as written and as sealed).
- `Book.SealResultOnce` and `Book.QueryCommitted` refuse a released book with `ErrReleased`.
- `Record` values the book returns also carry their own copy of the header's `Reproduction` marker.
- New: `Book.SealResultOnce` seals an Evidence Result at most once, under the book's own report lock, looking in the committed log (after committing any record a failed append left pending). The derived, window and pack reports use it, so a Result left pending by a substrate failure is found on the retry instead of sealed twice.
- The Examples that run capsule-engine (`Example_admitAPeer`, `Example_staple` and the front door's `ExampleEvaluatePack`) moved to package `agentact`.
- Migration step, after this merges: `report/go.mod` pins this library at the pull request's own commit, which carries `agentact`, until a follow-up pin bump moves it to the main merge commit.

### Added: the x-deal-v1 entry check (#773)

- `xdealv1.EntryOf` reads one party's copy, the bundle `deal report --share ... --bundle` writes, and says whether that party entered a ruling. The copy must carry the whole deal book its report rests on, every record from the agreement to the checkpoint. The states:
  - `entered`: the party's statement naming the ruling is in its book under the copy's checkpoint, which is signed by the checkpoint key its agreement names, and a receipt from a witness the agreement names verifies over the cadence checkpoint that carries that book checkpoint;
  - `entered_unwitnessed`: the same, without such a receipt;
  - `not_entered`: by its signed time, the copy's checkpoint is after the ruling's witnessed stamp, and it holds no such statement;
  - `not_shown`: the copy's checkpoint is not after the ruling's witnessed stamp, or the ruling has no witnessed stamp.

  The ruling's time is the time a witness the agreement names gave the adjudicator's stamp that covers it, never the ruling's own `at`.

  None of these is a refusal. The proof is the party's own records; the copy, a disclose act, is how they reach the adjudicator.
- `evidencebook.VerifyWitnessReceipt` verifies a witness receipt for another party's cadence checkpoint, with the check `Cadence.Witnessed` applies to the holder's own.
- Rust and Python: #774, #775.

### Fixed: a statement reads the same at admission, after reopen and in every language (#1072)

- **The bug.** A `subject_root` stating `{"subject_id":"b","SUBJECT_ID":"a"}` was admitted as subject `a`, because Go's JSON decoder matches member names without case and keeps the last; the book stored the canonical header, which read as `b` after reopen. A key range proof for `a` then went from three matches to none, and members under `a` were refused. A lifecycle statement spelled the same way could change a record's retention state across a reopen.
- **The fix.** A book holds every statement in its canonical form, so admission, the record `Append` returns and a reopened book read the same bytes; a statement repeating a member name, or holding invalid UTF-8, is refused. The strict readers (subject, window, book close and disclosure policy statements, disclosed headers, `index_root` statements in a subject bundle, `capsulectl-deal`'s evidence request and answer file, `capsulectl-book`'s backfill source and service file, and `report`'s presentation block) read member names exactly and once, and the trust policy reads its own member names exactly (`encoding/json/v2`), as the Rust and Python readers do. `testdata/subject/admission.json` now refuses case variants of a statement's member names.
- **Upgrading.** A book holding a `subject_root` an earlier release admitted under a case variant of a member name does not open: dropping its subject silently would also drop the close that bounds its members.

### Added: the record and report calls, `Book.RecordAct` and `Book.EvaluatePack` (#895)

- `Book.RecordAct` seals one act of the book owner's agent, in capsule-engine's action form (the JSON `capsule-engine check --action` reads), as an `agent_act` record, a producer claim (the owner's own word, which no one else has checked). The book refuses an `agent_act` record whose act the engine cannot read, whichever call appends it. An act the rules engine cannot read is refused and seals nothing.
- `Book.EvaluatePack` runs a capsule-engine rules pack (capsule-engine's `guard` engine; this package decides nothing itself) over those acts in log order, each against the earlier ones, and seals the outcome as an Evidence Result v0. Each claim is one rule on one act, tier `recomputed`, grade `self-attested`. A rule that does not apply has no claim and counts in `excluded_not_applicable`, and no rule is rolled up to one verdict. It returns the bundle rooted at the Result, with the contract report, which `report.Build` renders. Rows the engine reports that are no rule of the pack are left out. Running it again over the same acts finds the Result it sealed. Acts to which no rule of the pack applies are refused, since there is no claim to report. The bundle carries every act in the book in full (amount, currency, target, operator, developer), so share it, or the page built from it, only with someone who may see all of them.
- docs/GUIDE.md opens with "Start here: three calls", which points to record an act, get the report and open a deal (the `deal` package, #899).

### Fixed: a deal still reports after the other side forks at its first record (#878)

- **The bug.** If the other side signed two different agreements as the first record of its deal book and sent both, the holder counted nothing of that book. Its status and every report then failed with "an offerer writes its agreement after the acceptor's it holds". An honest party could not show its deal or answer an adjudicator.
- **The fix.** The holder now reads the branch its own book names as received (its records' `seen`), on either side of the deal. The deal both sides signed starts from it, and `rests_on.counterparty.fork_at` stays 1, so a page can say the other side's book forked at its first record. This matches the branch the adjudicator reads (`GatherCase`). A holder whose book names neither of two first records reads nothing of that book: the deal reads awaiting before agree_by and not started after, with the fork shown (Steven's ruling u217). `Start` in Go, Rust and Python reads an offerer that counts no acceptor agreement that way instead of refusing it.

### Added: the held store and `held_bundle`, a peer bundle a Close relied on, held in full (#116)

- `Book.Close` with a `PeerClose` now holds the peer bundle its tallies rely on: it appends a `held_bundle` record (`RecordTypeHeldBundle`) whose one payload is the bundle's octets as received and whose statement is `HeldBundleStatement` (`bundle_digest`, `peer`, `relied_by`), after the Close's window and before the Close, which cites it in its header. The Close body is unchanged. `VerifyBundle` now keeps the bundle's octets as `VerifiedBundle.Bytes`, and the tallies are computed from those octets re-read. A Close retried after a failure reuses the uncited `held_bundle`; the window ends before it, so the held bundle stays outside the window it is evidence for. `Reconcile`, and a Close without a peer Close, hold nothing.
- `SetRetention` refuses to delete a `held_bundle` record while a kept record cites it (`ErrHeldCited`), a Close not yet appended included; a Close has no retention state, so the bundle a Close relied on stays.
- On a windowed store, a window in its grace takes the `held_bundle` a citing Close appends, and only for a Close it would take: the Close is checked against the window before its bundle is held. `VerifyWindowChain` accepts such a `held_bundle` in a boundary's tail when a later close/v1 in the tail cites it; a late `held_bundle` no Close cites is a named finding.
- `Book.Acknowledge` names the counterparty's Close by its record id and keeps no copy of it: no reconcile relies on it, so the counterparty's account is held by digest.
- A bundle carries a `held_bundle` payload only when the request sets `BundleRequest.DiscloseHeld`; under payloads=selected it is otherwise withheld by digest, so a bundle discloses no more of the counterparty than before.
- `Shelf.Held(citingRecordID, digest)` reads one copy of a held item by the record that commits it, any log's, the journal's included; `Shelf.HeldBy(digest)` lists every copy (`HeldCopy`), each with its own retention state and whether its bytes remain, and the received store's copy or tombstone. The digest is SHA-256 of the octets held.

### Changed: a Close citing a peer Close, and payloads=all over a held bundle, refuse what they accepted before (#116)

- `Book.Close` with a `PeerClose` refuses (`ErrInvalid`) a peer bundle without its octets (`VerifiedBundle.Bytes`, which `VerifyBundle` sets), or whose octets are another bundle than the one it names, before anything is written. A caller that builds a `VerifiedBundle` by hand, or keeps only its parsed fields, now passes the bundle `VerifyBundle` returned.
- `Book.Bundle` with payloads=all refuses (`ErrInvalid`) a selection that holds a `held_bundle` record unless the request sets `DiscloseHeld`, since payloads=all cannot withhold its payload.

### Added: `Cadence.HistoryCard2`, the shelf's `history_card/2` staple (#626)

- `Cadence.HistoryCard2(ctx, n, window)` builds the profile's `history_card/2` over the cadence log as a staple: the finished ticks at the sampled positions `P(n-1, window)` (Evidence Request -03, `history_card/2`), as of tick `n` (0 for the newest finished tick), each with the consistency proof from the one listed before it. It holds no record content and no deal counts, and `CheckStaple` accepts it for the shelf's signer. Only the sampled ticks are read, so it has no tick cap: the cadence's `history_card/1` staple is refused past `DefaultMaxAnswerItems` ticks (#354). Window 0 is `DefaultHistoryWindow`, and a window outside 1 to 64 is `ErrInvalid`. Offer staples carry `history_card/2` only. `Cadence.HistoryCard`, and `Book.Staple`'s `history_card/1` and `standard_history/1`, stay for callers that have not moved yet and are deprecated (removal: #692). Cards answered on a signed ask are unchanged.

### Changed: `deal standard-history card` builds a `standard_history/5` card by default (#996)

- **The default card is `/5`.** With no `--derivation`, `capsulectl-deal deal standard-history card` counts x-deal-v1 deals as `standard_history/5` (it counts what `/4` counts, plus shop purchases paid up front). `/3`, `/4` and `standard_history/1` still build when asked. The default card can count more deals than before: a deal with no witnessed time (`/3` left it out) and a shop purchase paid up front. The History card module (what `capsulectl presentation build` resolves a `/5` bundle to) draws the card; the module vendored here is the one capsule-viewer `go/v0.32.0` released.
- **The Goose example follows.** Its sample admission pack asks `history_card/2` where it asked `history_card/1`, and its node answers `history_card/2` only: a `history_card/1` request gets a signed `derivation_unsupported` refusal.

### Added: a host stamps many holders' shelves with one witness request per interval (#1085)

- `StampHost` (`OpenStampHost`) is a host that runs the shelves of many holders and has one checkpoint of its own witnessed per interval, so the witness's load grows with hosts, not holders. Each host tick puts every member's newest shelf checkpoint at a fixed slot (SHA-256 of a tick salt, the member's checkpoint key id and its log id, modulo 2^32) of a depth-32 tree whose empty subtrees take seeded values, and appends one entry to the host log that commits to the tick salt and the root. `Request` claims at most one witness request per interval (stored before it is sent, so a run that dies after sending does not let another send in the same interval), sends the newest host checkpoint again while it has no receipt and never a backlog, and an on-demand claim is outside the schedule. `Hand` takes a member's head only from a joined member, signed by its key, extending the last one the host took, shown by consistency: the host's own continuity check, which is not independent of the holder (no witness checks a member's shelf log for forks).
- `WitnessReceipt` gains an optional `HostChain` (`host-log-witness/v1`): the receipt is then the witness's over the host's checkpoint, and the chain takes the holder's shelf checkpoint to it (the checkpoint's leaf, the slot recomputed from the tick salt, the path, and the tick's entry included under the host checkpoint; a later head with a consistency proof when the member's checkpoint at the tick is later than the covered one). `VerifyWitnessReceipt`, `VerifyWitnessReceiptTime` and `Cadence.Witnessed` check it, so every reader of a holder's receipts (a ruling's witnessed time, the entry check, record time, `Receipts`) reads a host-stamped checkpoint through the same call. A receipt without a chain is checked as before; receipts held from before verify unchanged. Reported as a stamp through a host log, never as fork detection.
- `Cadence.HandToHost`, `Cadence.HostIdentity` and `Cadence.AdoptHostProofs` link a shelf to a host: the shelf hands over its newest checkpoint with a consistency proof from the last one the host took, and takes the host's proofs (`StampHost.MemberProofs`) for its own finished checkpoints, each at or before a member head, the earlier ones through the head.
- The text is agent-action-capsule's `spec/host-log-witness-v0.md` (agent-action-capsule#726). Go only: the Rust and Python implementations do not carry it.

### Changed: a bundle that suppresses the header lists the caller-sealed records whose header travels inline (#1334)

- A caller-sealed record (`AppendCapsule`) carries its header inside its Capsule, so `Suppress: [HeaderMember]` never withheld it. The bundle's disclosure statement now lists every carried record in that case as `inline_headers` (new optional member; also `Bundle.InlineHeaders`), so a bundle that looks withheld is not read as content-free. `BundleRequest.RefuseInlineHeaders` opts into a strict mode that refuses such a bundle, naming the records, before any disclosure record is appended. Private statement content belongs behind `field_commitments`. Nothing changes for a request that does not suppress the header or carries no caller-sealed record.

### Fixed: judge record family text, checker and licence (#1459)

- `spec/judge-record-family-v1.md` sections 2 and 6 and the descriptions of `adjudication-v1.json` and
  `evaluation-report-v1.json` now say what the schemas require: a report-level `judge_pin` and a
  per-case `method`, with no per-case `basis`. No schema constraint changes.
- `schemas/check_judge_record_examples.py` tests `close/v1`'s one-`cites` limit, every
  `adjudication-response/v1` condition and both `epistemic_type` errors.
- The unread copy `schemas/vendor/close-v1.json` is removed; the store's copy is in capsule-evidence.
- The files with a BSD-3-Clause header are covered by the new `LICENSE-BSD-3-Clause`, listed in the
  README; `capsule-evidencebook` declares `Apache-2.0 AND BSD-3-Clause` and ships both texts.

### Added: the judge record family, moved from agent-action-capsule (agent-action-capsule#853)

- `judge-record-family-v1`, its schemas, example fixtures (`testdata/judge/`), generator and checker moved here from agent-action-capsule (agent-action-capsule#853). `close/v1`, `calibration-summary/v1` and `x-evidence-links` are defined in agent-action-capsule's `spec/evidence-result-v0.md` section 4.6.

### Added: the keep copy's `book.opening` carries the buyer's opening intent and the seller's name openings (#1174)

- `ReportBook.Opening` (`ReportOpening`, `OpeningTexts`, `Opened`) is a new optional member of the x-deal-v1 bundle extension, on a holder's stand-alone keep copy of a buyer whose agreement cites an intent that names the seller (Steven's u561 item 3). It holds that intent record and the `{nonce, text}` openings of its `seller.name_commitment` and, when the intent has one, its `seller.domain_commitment`. A copy for anyone else never carries it (u499).
- `VerifyReportBundle` refuses an `opening` on any copy but a keep copy, one whose agreement is not the buyer's, whose intent the agreement does not cite by digest, whose seller is not the agreement's counterparty (`SellerMatches`), or whose openings do not open the intent's commitments.
- A reader from before this member refuses a keep copy that carries it, as it refuses any unknown book member. Rust and Python read it from the same release.
- The report package (`checkReceiptBundle`, what `book report build --receipts` carries into a settlement report) refuses a receipt whose x-deal-v1 extension carries `book.opening`: the member holds the buyer's own limits in the clear, so a copy for another reader, a keep copy in a settlement report included, never carries it (ops u565, u553). It is the `report` module's change.
- Producing the member on `deal report` is the capsulectl change that follows (#1174).

### Added: x-deal-v1 pairs and originals signed with ML-DSA verify (#1355)

- `dealprofile/xdealv1`: `VerifySent`, `VerifyBook` and `VerifyReport` verify a pair whose record is
  signed with ML-DSA-65 or ML-DSA-87. Such a pair's `key_id` is the key's thumbprint, as AAC
  defines it, and the pair carries the key in a new member, `public_key`; Ed25519 pairs do not
  change. `Pair`, `BookPair` and `ReportPair` take the ML-DSA public key as an optional argument,
  which an ML-DSA envelope needs. The Rust and Python readers of `evidencebook_deal` read such
  pairs too.
- `capsulectl`: the originals stores that `capsulectl-book` and `capsulectl-deal` open themselves
  accept records signed with an ML-DSA key listed in the profile's `trusted_cose_keys`.
- `deal`: on a shelf that signs its records with an ML-DSA key (`ShelfConfig.RecordIdentity`), that
  key is the one an offer names, and every pair the store builds carries it. A holder builds and
  verifies the counterparty's half when either side signs with ML-DSA. `xdealv1.SignerKeys(shelf)`
  is what `Pair`, `BookPair` and `ReportPair` need for a shelf's own records.
- An adjudicator still signs with Ed25519: `xdealv1.SealRuling` refuses an ML-DSA shelf
  (`ErrAdjudicatorKey`) before anything is appended.
- The root package adds `ForeignBundleWithKeys` and `OpenOriginalsFileWithOptions`.
- `capsulectl-book`: a store directory that holds an ML-DSA-65 record key (`record-key.json` and
  its seed) signs its records with it; no command creates one yet. With the capsule-cli it now
  requires, `publish` works on such a book when the profile lists the key in `trusted_cose_keys`.
- Nothing signs with ML-DSA by default yet, not every command reads an ML-DSA record yet, and the
  payment check does not read an ML-DSA signed leg yet (agent-action-capsule#911).
- `capsulectl-deal`: a deal store whose directory holds an ML-DSA-65 record key runs an
  x-deal-v1 deal under it: the key names the party, signs every record and the sealed report, and
  `verify --bundle` checks them with the keys in `trusted_cose_keys`. A missing seed, or both key
  files lost, refuses to write; nothing falls back to Ed25519. Not yet for such records: an HTML
  page (refused), an x-deal-v0 deal's report (refused), and payment checks over ML-DSA legs
  (evidencebook#1552). No command creates the key yet.
- `capsulectl-book`: window chains and report coverage are checked with the ML-DSA keys in
  `trusted_cose_keys`.
- `spec/verification-display-v0.md`: a bundle whose only shortfall is a checkpoint the page did not
  check is drawn as incomplete with its records, never as verified (section 8, I1). The
  `testdata/viewer-core-text` corpus drops its "failed, records still shown" banner case (#1554).
  A behavior change: a page whose witness receipt, parent log's witnessed checkpoint or gating
  category coverage failed is failed and shows the refusal, so it hides records that case showed.
- `capsulectl-book` and `capsulectl-deal` answer a correlation request with every record whose
  `subject_ref` or `correlation.exchange_id` is the identifier. Before, a record that had an
  `exchange_id` was answered under it alone, and a record citing a subject root was answered under
  that subject's id; citing one now puts a record under nothing. So a responder may disclose a
  record it did not before (evidencebook#1513, through the store these now require).

- **Changed:** `capsulectl deal offer --help` now lists every member of the `--input` file with its form (including the members `terms` takes) and carries a minimal offer a person can save, edit and run, and a refused field now tells the person to run the command with `--help` for the fields it accepts, instead of pointing at a "documented format" the help did not hold (evidencebook#1119).
- **Changed:** capsulectl takes capsule-cli's merged Result schema change (an optional claim member `subject_bundle`, display-only), so `book result build` admits a Result whose claim carries it; the book plugin's pinned-schema test now names aac `4ed9a4c6` and vendors aac's six `subject_bundle` vectors (#1126).

### Changed: capsulectl's and report's Result gate admits `subject_bundle` (#1092)

- `report/` requires capsule-cli at 0d3ef83f3b9d, the pin `capsulectl/` already carries, whose Evidence Result v0 schema admits the optional claim member `subject_bundle` (capsule-cli#667; agent-action-capsule spec/evidence-result-v0.md section 4.5). `capsulectl book result build` seals a Result whose claims carry it, and `book result open` and `book report build` read it; a malformed `subject_bundle` (a string, a list, another algorithm, uppercase hex, an extra member) is still refused. This closes the gap the previous entry names: a producer writes the member only once its readers admit it.

### Changed: `book backfill run --case-books --place-at-stated-time` commits a case's records at its stated time, marked in each record (#1325)

- `capsulectl book backfill run --case-books --place-at-stated-time` (opt-in; without the flag nothing changes) commits each case's records at the case's stated time (the latest source row's `at`, one UTC day per case), so `book close --case ID --period day --date <that day>` covers them. Each such record carries the digested header member `placement` (`clock: "stated"`, `time_rung: "self_attested"`, `actual_commit_at`), the Close says how many records it covers are placed (`placed_records`), and the Close and checkpoints keep the real time. A placed record never follows a live one and times in a case book never move backwards. `book case publish --backfilled` appends to a placed case book in a separate invocation. New in the root package: `Config.AllowPlacement`, `Entry.PlacedAt`, `Header.Placement`, `Header.PlacedRecords`; the Rust and Python header readers take both (evidencebook#1325).

- `PolicyCheck` reads a `policy_declined` as `policy_mismatch` only when the asker shows the pinned checkpoint, signed by the responder, of the log its retained commitment carries. A `policy_declined` of an answer the member lists, without that evidence, reads `NOT_CHECKED`. Pass it in `RetainedPolicy.LogID` and `PolicyEvidence.Checkpoints` (`PolicyCheckpointProof`, now re-exported). Breaking in Rust: a struct literal of `RetainedPolicy` or `PolicyEvidence` must name `log_id` and `checkpoints` (#1560, #1559; from capsule-evidence's store).

- The shipped disclosure policy's name is now "evidencebook default v1" (`DefaultPolicyName`), so the library's API default no longer names a company (#1163). Its settings are unchanged. A book that adopts the default after this change seals the new name. A book that already adopted it keeps its sealed policy record as it is: the policy still reads "Action State default v1" (`LegacyDefaultPolicyName`), still verifies, and carries that name unchanged into later policy changes and window rollovers, because the name is part of the policy's digest and a sealed record is never rewritten. Both names are accepted when a policy is read; nothing writes the old name into a new adoption.

- **Changed:** README no longer names the company's packs page or the Muse integration, and its install and use sections are one runnable program (a new module, `go get`, `main.go`, `go run .`) that was run against `v0.26.0`. docs/GUIDE.md drops "Integrated Design" and the "until Muse moves" condition (evidencebook#1151).

### Fixed: an x-deal-v1 holder no longer holds a counterparty agreement of its own role (#884)

- `xdealv1.ReceiveProfile.Admit` holds a counterparty's deal book only when its agreement takes the other role than the holder's agreement, or, at an offerer holding only its offer, the role the offer did not take. Before, such an agreement was held and the History card read the deal as "stamped by both".

### Added: capsulectl-book `record append` puts `daily_run` and `case` rows in a book for a report's calendar (#1217)

- `capsulectl book record append daily-run --at <RFC 3339> [--judgment J] [--pack P]` and `book record append case --at <RFC 3339> --verdict V [--requirement R] [--case-id C] [--pack P]` seal one `daily_run` or `case` record, signed as a `producer_claim`, dated by `event_time_claim` (the report never reads `committed_at`) with `statement.judgment` / `statement.verdict`, `statement.requirement`, `statement.case` and `statement.pack`. The record types are closed to these two. `--at` later than now is refused; a past time is allowed. The same row again adds nothing and prints the record it holds (`already_recorded`); each append prints `record_id`, `seq` and `book_id`, which a dataset plan's population needs (`book_id`, `through_seq`).
- `book result build --plan` cites the records of the dataset's `daily_run` and `case` rows from the Result, so a bundle rooted on it discloses their headers and a report's chart over them is no longer refused as withheld.
- `book report build --charts FILE` reads a JSON list of view entries (a calendar or by-period view of chart specs, capsule-viewer `docs/design/report-views.md`) and has the report state each chart's window and values from the Result's sealed dataset, refusing a view the viewer's checker refuses. A day with no recorded run draws "not run". It cannot be combined with `--permalink`.
- On a windowed store a row goes into the current window's book (a repeat after a roll still finds it), and a dataset plan reads one book, so a plan covers the rows of the window it names. A plan whose `where` filters on `statement.pack` refuses a row with no pack, so give every row of such a book `--pack`. `book result build` no longer reuses an earlier Result of the same statement that cites fewer records than the rebuild would.

- capsulectl builds against capsule-cli v0.1.9 (was v0.1.8): `capsulectl verify --history` reads `inference-service-history/1` and `/2`, and the core's other v0.1.9 changes ([capsule-cli v0.1.9](https://github.com/action-state-group/capsule-cli/releases/tag/v0.1.9)).

- capsulectl builds against capsule-cli v0.1.10 and draws its pages with capsule-viewer `go/v0.35.0`: a card with several reasons says each as its own sentence (an answer that passes the card back with `--shown-card` must pass that text exactly), a count line with an unchecked or failed check carries no pass mark, and mock or stand-in judge verdicts are marked ([capsule-cli v0.1.10](https://github.com/action-state-group/capsule-cli/releases/tag/v0.1.10), [capsule-viewer go/v0.35.0](https://github.com/action-state-group/capsule-viewer/releases/tag/go/v0.35.0)).

- Release set 2 (`release-set/release-set.json`): capsule-cli and capsulectl v0.1.10 on capsule-viewer 0.35.0, plus the OpenTelemetry Collector component (`capsule-collector-go`, a commit on capsule-evidence main).

- Release set 3: capsule-cli v0.1.11 and capsulectl/v0.1.11, on capsule-emit `go/v0.7.0`, checkpointed-local-log `go/v0.5.0` and the agent-action-capsule gate at `c37f241b9d8c` ([docs/RELEASE-SET.md](docs/RELEASE-SET.md#set-3)).

- Release set: `pins` takes capsule-cli's own pin file (`"component": "capsule-cli"`), whose `go.mod` may be newer than the
  set but not behind it, replaced, or off main, and `manifest --online` now checks that the set's `capsule-cli` commit
  requires the set's Go module versions.

- The repository pins release set 1 (`release-set.pin`) and its CI fails when `capsulectl/` or `report/` modules, or the built
  capsulectl binaries, fall behind the set; they may run ahead of it, as capsule-cli's may (`docs/RELEASE-SET.md`).
  `release_set_drift.py artifacts` takes `--pins`, and a set cut now holds `capsulectl/go.mod` to the set's versions
  (company-internal-all#214).
- capsulectl: `deal admit` recognizes a reused capsule-engine output by its refusal code, `CodeAdmitOutputReused`, not by the
  text of the library's reason (evidencebook#1487).

- **Fixed:** release set: `pins` scans an ignored install file for moving references too; `ignore` only excuses a file that names a
  component without pinning it.

### Added: the release set manifest and a drift check any product can run

- **One manifest.** `release-set/release-set.json` names one release-set version and the exact versions it carries: capsule-cli, the capsulectl release with its plugins and assets, capsule-engine, capsule-viewer (Go and TypeScript), capsule-emit, checkpointed-local-log, the gate, and the pack digests from `evidencebook-skills/packs/catalog.json`. Each entry is a released tag with the commit it names (a published release with its assets' digests where it ships any, the viewer script's digest from its npm package), or, where the linked commit has no tag, that commit on `main`; never a branch head. `release-set/schema.json` and `docs/RELEASE-SET.md` give the format.
- **One check.** `scripts/release_set_drift.py` validates the manifest (`manifest`, and `--online` for a live read of every entry), resolves a set once (`resolve --release`, `resolve --main`), and compares a product's pins (`pins`), installed binaries and assets (`artifacts`) and a compiled pack (`pack`) with the set. It exits 1 on a pin that is not the set's version, a floating or branch reference, a vendored copy of a component and an install file no pin covers.
- **First set.** Set 1 is capsule-cli v0.1.8 and capsulectl/v0.1.8, whose binaries link one AAC gate (`go/v0.27.0`) and ship an engine built from one capsule-engine commit; the viewer's TypeScript entry is `ts/v0.33.1` because `ts/v0.33.0` was not published to npm, while the release's own pages run the `go/v0.33.0` runtime without the 0.33.1 changes. A set must list the engine binaries and the presentation plugin.

- **report: ASG libraries bumped** (agent-action-capsule/go v0.27.0, capsule-cli v0.1.7, capsule-engine/go v0.9.0, capsule-emit/go and checkpointed-local-log/go at their 2026-12-08 commits). The Result check now accepts `applicability_as_of`; the page viewer bundled by capsule-viewer/go v0.33.0 does not read it yet (action-state-group/capsule-viewer#1022).

### Added: an x-deal-v1 copy carries the offer it rests on (#1065)

- **`book.offer`.** `StatusProvider.ReportWithBook` adds the offer the agreement cites to a keep or counterparty copy's bundle extension, as its sent pair `{record, agent_input}`, byte for byte as `StatusProvider.OfferPair` gives it (the pair the holder sent, else the one it received). A receipt reads the item, quantity and price from it (Steven's u561). An adjudicator's copy does not carry it (unruled), and a copy whose holder holds no pair carries none.
- **`VerifyReportBundle`** accepts `offer` only when it passes `VerifySent`, is a propose of the report's deal whose record digest is the agreement's `offer.digest`, and is signed by the deal's offerer.

### Added: a case set can state the UTC period it covers (#1219, 1 of 2)

- `report.CaseSetSelection` gains an optional `period` (`report.CasePeriod`: `from` and `to`, UTC dates, both days included). A case belongs to the period its first source row is on (`report.CaseSourceStart`: the earliest `source_time_span.earliest` of its `backfill_import` records, never the import time), so consecutive periods never share a case. A set sealed without a period is unchanged.
- `report.CheckCaseSet` reads each case's first source row from the import records its bundle carries (headers travel under `--payloads none` too), reports a case outside the set's period or with no timed row as a finding, and returns the period in `CaseSetCoverage.Period` and each case's `CaseLine.FirstSource`. The page's banner states the period and that the shelf may hold other cases outside it.

### Added: `report` reads a report over a set of case books (#1210)

- `report.VerifyCaseSet` checks, from a Result's bundle alone and under the holder's checkpoint key obtained independently, a report over many case books: the Result cites one `case_set` record (`case_set/v1`) and its `case_bundle` records (`case_bundle/v1`), each holding an Evidence Bundle v2 of one case book. Every listed case must be carried whole (seq 1 to its listed tree, every header verified, rooted at its case `subject_root`) under the holder's key, and cited by a claim. Its payloads must be all carried or all withheld, as its record states. A person's set must commit a person and hold only cases that name one. The Result's `coverage_report` must read backfill-only (capsule-viewer's rule) exactly when every published Capsule of every case was imported. Each gap is a named finding. `report.CheckCaseSet` runs the same rules over records a caller already holds, and `report.CheckCaseBundle` over one case bundle.
- `report.Build` takes `View.CaseSet{HolderCheckpointKey}`: required for a Result that cites a case set or case bundle and refused on any other; it cannot be combined with `View.Coverage`. With it, a set with any finding renders no page. A passing set is stated in a notice directly after the report: the case count, each case's line, that the conversation text is not in this copy when it is withheld, and what the check does not show. Such a page gets no permalink.

### Fixed: `book report check` says why a changed page conflicts (#1267)

- `capsulectl book report check --page <file>` on a page whose bytes match none of the page seals the book holds for its bundle now prints `stored state conflicts with the selected target or identity: this page matches no page the book sealed for this report (SHA-256 differs)` on stderr. Before, the line stopped after the conflict class, so the reader was not told the page differed. The JSON result (`"page":"mismatch"`) and exit code 5 are unchanged.

### Fixed: a page sealed in an earlier window checks as sealed after a later window seals another page of its bundle (#1269)

- On a store split into windows, `capsulectl book report check` looked in earlier windows only when the newest window held no seal for the page's bundle, and stopped at the first earlier window that held any. A page sealed in December therefore read `"page":"mismatch"` once January sealed another page of the same bundle. It now looks through the windows' books newest first, stopping at the first seal of the page's SHA-256 that a checkpoint covers (`match`); with none, a seal of it no checkpoint covers yet reads `not covered by a checkpoint`, and `mismatch` only when some window holds a seal for the bundle and none is of this page.

### Changed: a report page files each claim's receipt under the subject of the records it cites (#116)

- `report.Build` with `Receipts` now finds each claim's deal from the records the claim cites. It reads them with `SubjectsOfRecord`, using only the headers that the bundle's evidence-book verifier checked. When none of the cited records is a member of a subject, the deal is the part of the claim id before `::`, as before.
- The page receives each claim's deal through capsule-viewer's `receiptDeals` option, so `report/` owns the rule and the page keeps no copy of it.
- `Receipts` are now also refused when a claim cites members of two subjects, when a claim's deal is `__proto__`, or when the evidence-book verifier refuses the bundle, even if the page would build without `Receipts`. No receipt is then filed by a claim id's prefix.
- A receipt is still refused when the claims of two deals cite the exchange it names. A supporting record that claims of two subjects both cite does not block either subject's receipt.

### Added: `report.View.Coverage` checks and states the range a report over time windows covers ([#689](https://github.com/action-state-group/evidencebook/issues/689))

- For a report over a holder's time windows (window books, #689), `View.Coverage{HolderCheckpointKey, Witnesses}` has `report.Build` check, from the bundle the page embeds and under the holder's checkpoint key the caller obtained, that the windows link, tile the range the report's window chain states, and each has its answer (`evidencebook.VerifyReportCoverage`). A range with any gap is refused, each gap named, and no page is rendered. A covered range is stated in a banner above the report, in the shell's own `aac-banner` classes, with what the check does not show: without witness receipts the windows' continuity is as the holder signed it (with a witness directory given, that every window's final checkpoint carried a receipt that verified), and no check shows that an answer holds every row of its window. `Page.Coverage` is what the check found.
- Like a wording layer, the banner lives in the page, not in the bundle, so a page built with one gets no permalink. Coverage without a holder key, on a diagnostic page, or on a report that cites no window chain, is refused.
- `report` now requires the evidencebook module at the commit that adds window books (#800).

### Changed: the coverage banner names each placed deal and states the report's limit (#797)

- On a report over a deal store's windows (#797), the banner `report.Build` writes for `View.Coverage` also says how many deals are placed in the windows and that each has its answer over its whole book, and lists each deal's line in a collapsible list after the report's limit: its answer covers its whole book, through the checkpoint it is anchored at, records after its window included. A placed deal with no answer, or one answered at a tree the window chain does not prove, is a gap, and no page is rendered. The banner ends with the report's limit (each answer proves its rows are in the holder's log; the rows' field values are the holder's word; no proof shows that no row was left out), in place of "no check shows that an answer holds every row of its window."
- `report` now requires the evidencebook module at the commit that adds journal windows and placed deals (#846).

### Fixed: `book report coverage` prints a case set's period beside its selection (#1268)

- `capsulectl book report coverage` over a case set sealed with `book case set seal --from/--to` prints the set's `period` (`{"from": "...", "to": "..."}`, the object `case set seal` prints) beside `selection`, so its reader sees the period as the run's scope rather than the whole shelf. A set sealed without a period prints no `period` field.

### Changed: `report` requires the library at 9ae62286, which has the front door's calls (#895)

- `report/go.mod` requires the `evidencebook` library at 9ae62286 (was 3550482e), which carries `Book.RecordAct` and `Book.EvaluatePack` (#908). A new Example, `Example_frontDoor`, runs the three calls end to end: it records three acts, evaluates them under capsule-engine's Everyday Rules 0.3.8, renders the bundle with `Build` as the contract report (VALID, 21 claims), and seals and checks the page with `SealPage` and `CheckPage`.

### Added: `report.Page.IgnoredReceipts` lists the receipts no deal cites (#764)

- A `View.Receipts` entry whose exchange capsule no deal's claims cite is neither carried nor held (a node hands over every exchange it holds, and the report's window decides which became deals), and `Page.IgnoredReceipts` now lists its exchange capsule ids, in the order given, so a caller that meant to carry one can tell a mis-keyed id from a deal it handed nothing for. A capsule cited by the claims of two deals is still refused.

### Changed: report pages print named UTC, not the reader's zone (#1170)

- `report.Build` marks every page it writes, sealed or draft, as a copy made to send (`trust.copy: "shared"` in the page's render options, capsule-viewer `receipt-presentation.md` R6). The pack's generated time and the time the page's checks ran in the reader's browser are both printed as named UTC, whatever zone the reader is in. There is no private reader-zone mode: the page is always the sent form. The pin is capsule-viewer/go at `fbf08aa`. Needs a new `report/v*` tag; none is cut here.

### Added: `report.Receipts.Gate`, the caller's own check of each carried receipt ([#735](https://github.com/action-state-group/evidencebook/issues/735))

- When set, `Receipts.Gate` runs on each carried receipt bundle after the page gate, and a non-nil error refuses the receipt, so no page is built. capsule-cli's page gate no longer reads deal sections (capsule-cli#609). The caller that defines the receipts' format checks them here, and `report` stays generic and links no format's code. capsulectl-book passes the deal plugin's `capsulectl deal verify --bundle`.

### Added: `report.Receipt.NotClosed` marks a deal that had not closed when the page was built ([#778](https://github.com/action-state-group/evidencebook/issues/778))

- A `Receipt` sets exactly one of `Bundle`, `Held` and the new `NotClosed`: the deal had not closed when the page was built (an invoiced exchange with no settlement or delivery recorded yet), so it has no receipt, and the page says so apart from a held receipt and from a deal with no entry (a page built wrong). `report.Build` hands the deal ids to capsule-viewer's `OfflineOptions.ReceiptsNotClosed` (capsule-viewer#358), so `report` requires capsule-viewer go v0.23.0. A `Receipt` with none or more than one of the three is refused.

### Added: `report.View.Receipts` carries deal receipts into a settlement report (#764)

- `report.Build` takes `View.Receipts`: the receipt module a page opens a deal's receipt with (`capsulectl.deal-view/v0`, its manifest pinning the script and stylesheets; the composed receipt module is refused until a composed bundle, rooted at the composer's composition record, can be bound to its deal) and the receipts the holder hands over, each either a receipt bundle or `Held`, the holder's share policy keeping it off the page ([capsule-viewer#228](https://github.com/action-state-group/capsule-viewer/issues/228)). A receipt names the exchange capsule it was fetched by (`Receipt.Exchange`); `Build` maps it to the one deal (the part of a claim id before `::`) whose claims cite that capsule as evidence. The report never evaluates the policy: the caller states it, and nothing is carried by default, so a `View` with no `Receipts` builds the same page as before. A receipt whose capsule no deal cites is ignored (a node hands over every exchange it holds; the report's window decides which became deals), and a deal no receipt names reads "Receipt not carried with this page".
- That a bundle is the receipt of the exchange capsule's deal is the caller's word: nothing in a plain receipt names the capsule a Result cites. [agent-action-capsule#674](https://github.com/action-state-group/agent-action-capsule/pull/674) and [capsule-viewer#353](https://github.com/action-state-group/capsule-viewer/issues/353) are to give the Result a digest to check it against.
- `Build` refuses, before rendering, an exchange capsule that the claims of two deals cite, two receipts for one deal, a bundle that does not pass the page gate (`cli.PageGate`, the verdict a deal page is written under) or that the module's manifest does not take (its `requires` bundle kind and extensions and `forbids` extensions and profiles), receipts on a Result with no deal, and receipts on a diagnostic page. `Page.Permalink` refuses a page with receipts: the permalink carries the bundle alone.
- `report/go.mod` requires capsule-viewer go v0.22.0, the first release with `OfflineOptions.Receipts` ([capsule-viewer#351](https://github.com/action-state-group/capsule-viewer/pull/351)), which refreshes the page runtime: the three committed report pages under `report/testdata/presentation` are rebuilt.

### Changed: a settlement report opens its receipts with capsule-viewer's receipt modules (#869)

- `report.Receipts.Module` is now `Modules`, the receipt modules the page carries. Each must be one of `report.ReceiptModuleIDs()`: `capsuleviewer.receipt.unilateral/v0` and `capsuleviewer.receipt.seller/v0`, from capsule-viewer's Go package `receipt` (capsule-viewer#383). Each may be given only once, and at least one must be given. A carried receipt must be one that at least one of them draws. `report.ReceiptModuleID` (`capsulectl.deal-view/v0`) is removed, so a settlement report no longer opens receipts with evidencebook's deal view. A composed (two-sided) receipt is still refused, as before. This is a breaking change for callers, which today means capsulectl-book, which moves in the next capsulectl release (#869).
- `report` requires capsule-viewer/go v0.26.0, whose page runtime opens a carried receipt with those modules. In a report, the owner's copy reads as a shared copy, with the verifier's top line. The committed presentation pages are rebuilt on it.
- A carried receipt is held to the verdict of the page that opens it. That is capsule-cli's page gate or, for a producer-selected receipt such as a Mesh node's, agent-action-capsule's page verdict (`bundle.VerifyBundleForPage`, `bundle.Verified`), which the page runtime applies. Before, a producer-selected receipt was refused because strict verify calls it INCOMPLETE. Any other unmet check still refuses a receipt.
- `capsulectl/go.mod` also moves to capsule-viewer go v0.26.0. capsulectl builds report pages with the report module's runtime, and its copies of those pages and their snapshots (`capsulectl/testdata/presentation/4-monthly-outcome` and `5-monthly-compliance`) follow the report module's pages. The only change is the viewer version the page names. capsulectl-book still opens receipts with the deal view until it moves to report v0.9.0.

- `Book.RequestSentWithCommitment` records a sent request as `RequestSent` does and also keeps a JSON object the requester held from the responder when it asked (such as the responder's advertised commitment) as the optional `commitment` member of the `evidence_request` statement (`RequestStatement.Commitment`). The book never reads or checks it. It is the requester's own copy, and the responder does not sign it in this record, so no card, count or check may read it as "the responder committed to X"; only a later step that verifies the object under the responder's key can give it that weight. A record without the member reads as before, and a reader that does not know the member ignores it. Rust has the same as `ask::request_sent_with_commitment` (Mesh-LLM/capsules-plugin#368, row B3).

### Added

- x-deal-v1: a `verdict` may carry `rules_input`, the record id of the `rules_check_input` record that holds what the rules checker read; Go, Rust and Python read it (#1379). A reader that predates it refuses a verdict that carries it.
- `agentact.RulesResult` replays a recorded rules check with capsule-engine's `guard check` evaluation and reports each rule of the pinned pack as an Evidence Result claim, with `agentact.RulesInput`, `DecodeRulesInput` and `ParseGuardCheck` (#1379). The module now requires capsule-engine at 11c53a5988ec.

- `capsulectl deal rules-result` lists each claim with whether the two records it cites resolve (the input on the
  deal's rules book, the verdict in the owner's journal) and counts the claims that do not as `unsupported`, with or
  without an agreement ([#1380](https://github.com/action-state-group/evidencebook/issues/1380)).

### Changed: the book sealer writes `evidence_time_marker` `{"rule":1}` on every record it seals, a plain live book's included (#1336)

- Every record a book seals now carries the signed Capsule member `evidence_time_marker` (`{"rule":1}` plus the markers its header carries), so a Capsule without the member means only "sealed before this change, or caller-sealed, or by another producer", and a record with `{"rule":1}` alone is provably unmarked. Go (`Book.seal`), Rust (`seal_record`) and Python (`seal_record`) all seal it. The cutover is this change, not #1330: a plain live book sealed no member between #1330 and now, so its records read as unknown like older ones. `Book.AppendCapsule` keeps its rule (`Book.TimeMarkerFor`): a plain book's caller-sealed record still carries no member. Records already stored never change. **The bytes of every new plain-live-book record change** (its Capsule gains the member, so its id and signature change, and with them every record that cites it and every checkpoint root that covers it), so the interop, shelf, subject, derivation, standard-history and deal vectors and the Personal-Agent History responder run were regenerated, and `docs/THIRD-PARTY-VERIFIER.md` quotes the new pins and record ids. A Go caller that decodes a bundle into `map[string]any` with plain `encoding/json` and hands it to the AAC verifier now fails on the member's integer (`capsule_id_uncomputable`, float64): decode with `json.Number` (capsule-cli's `DecodeBundleJSON`).

### Added: a settle record's `rail` (#1185)

- An x-deal-v1 settle record may carry an optional `rail`, a token: `simulated` for a payment that moved no money, or the id of the real rail it ran on, as the producer's run knew it. It is absent when the producer did not know, and is never inferred from a payment reference, a forum or a domain, so a record without it reads as it always did. Only a settle record has one.
- `xdealv1.SettleBody.Rail`, `xdealv1.RailSimulated`, `xdealv1.ValidRail` and `deal.SettleIn.Rail` (sealed on a payer leg when the rail answers, never on the send). Go, Rust and Python hold the same schema and replay the same vectors (`testdata/deal-v1/records/settle-rail.json`).

### Fixed: `xdealv1.SharedOperator` labels a party's own key with no stamped time (#822)

- An adjudicator key equal to a party key is now labeled "not independent (shared operator)" whatever the stamped time, a zero one included. One key is one operator at every time, and only a binding's validity window needs the time. Before, a ruling with no witnessed stamp time went unlabeled even when its adjudicator was a party.

### Added: `xdealv1.SharedOperator` marks a ruling "not independent (shared operator)" from a controller binding ([#780](https://github.com/action-state-group/evidencebook/issues/780))

- `SharedOperator(ruling, agreement, stampedAt, bindings, revocations)` returns `NotIndependentSharedOperator` ("not independent (shared operator)") when a valid controller binding with claim `same_controller_asserted` joins the agreement's adjudicator key to the ruling's buyer or seller key, and "" otherwise. An adjudicator key equal to a party key gets the label with no binding. A binding is judged at the ruling's stamped time, the time of the witnessed checkpoint covering it, which the caller passes in (never the ruling's own `block.at`, which its author sets, so an adjudicator cannot move it out of the binding's window); a revocation after the stamp does not remove the label; a bad signature, an inconclusive result or a binding of another claim shows nothing. There is no positive state: a reader shows this text or nothing, never "independent". It adds no record member and holds no list of any operator's keys. Rust and Python do not have it yet ([#782](https://github.com/action-state-group/evidencebook/issues/782)); showing it on the card is a separate change.

### Added: `ReadShelfWindowFrom`; a shelf opens a book's log without a probe of its own (#1040)

- `ReadShelfWindowFrom` reads a shelf file's stored window policy on a handle the caller already has open, so a host that keeps its own handle on the shelf's file opens no extra connection to read the policy. `ReadShelfWindow` is unchanged.
- A shelf asks its own handle whether a book's, cadence or host log is new before opening its CLL store, so a new log costs its CLL store's init and open only (no failed open and no read-only probe), and an existing one costs its open only. What it provisions and refuses is unchanged: a log the file holds any state of is never provisioned over.

### Fixed: a refused window policy leaves no shelf file (#827)

- `OpenSQLiteShelf` checks a window policy before it touches the disk, so a refused policy leaves no shelf or lock file behind (evidencebook#827).

### Changed

- The store, shelf, book and request code now comes from capsule-evidence
  (`github.com/action-state-group/capsule-emit/go/store`). This module's root
  and `adapter` packages re-export it, so import paths are unchanged (the API
  changes are below);
  store changes are made in capsule-evidence (#1398).
- `DefaultReceiveBounds` is no longer exported here: assigning a copy would
  have had no effect. Set `Receive.Bounds` instead.
- The re-exported types now report the store's package path to reflection; a
  program that stores `gob` type names registers the old ones with
  `gob.RegisterName`.

### Fixed

- A check an adapter reports more than once counts its weakest report, and a
  Close whose counts exceed its window places no records (#1398).

### Added: the subject convention v0, `subject_root`, `subject_close` and the subject bundle (#116)

- `Book.SealSubjectRoot` seals a `subject_root` record (`SubjectRootStatement`: `subject_kind`, `subject_id`, `membership`) declaring a subject by its shared exchange id. Its members are the records that cite it and carry the id at the `field:<pointer>` it names (`MembershipExchangeID` is `correlation.exchange_id`), or, for `log` membership, every record of a per-subject book after it; the root, a close and the holder's bookkeeping records are never members.
- `Book.CloseSubject` seals a `subject_close` record that `closes` the root and states the member count and the last member (`SubjectCloseStatement`). A subject need not close.
- The book refuses a second root for one id, a `log` root that is not the book's first record, a record citing a root without its id, a record in two subjects, a `subject_close` whose count is not the book's, a second close, and a member sealed after the close.
- `NewSubjectIDIndex`, the `subject_id` authenticated index, is a default index. It keys a subject's root, members and close by its id; a checkpoint commits its root only once it holds a leaf, so a book with no subject writes what it wrote before. `ProveKeyRange` over it commits even an empty root.
- A correlation subject names a record when the identifier is the whole value of its `subject_ref` or of its `correlation.exchange_id`; citing a `subject_root` does not put a record under its `subject_id` (#1513).
- `Book.SubjectBundle` builds the `subject_bundle/0` derivation that a `SubjectBundleDefinition` registered with `RegisterDerivation` grants, or the holder's own copy. The full form is an Evidence Bundle v2 with an `evidencebook/subject` extension (`SubjectExtension`) at the `holder_commitment` level (the index's key range proof) or the `log_prefix` level (every record from seq 1 disclosed: a per-subject book, or `DiscloseLog`), listing the members' foreign citations by digest. A full form's definition grants the whole header. The projection (`SubjectProjection`) carries the root and the visible members as their declared header fields (never `seq` or `links`), with no position, record id, proof or close, so a protected member changes none of its bytes; its completeness is the holder's assertion. `VerifySubjectBundle` checks either form (`VerifiedSubject`). `Respond` does not serve a subject bundle definition. Vectors: `testdata/subject/`.

### Changed: a record named `subject_root` or `subject_close` is checked (#116)

- `Append` and `AppendCapsule` now read a record of type `subject_root` or `subject_close` as the subject convention defines it and refuse one that breaks it (`ErrInvalid`); before, `record_type` was open vocabulary for these names too. A record such a caller sealed earlier, whose statement is not a subject root, still opens and declares no subject.

### Added: `SubjectsOfRecord`, the subject a verified bundle record is a member of (#116)

- `SubjectsOfRecord(records, id)` returns the ids of the subjects that the record `id` of a verified bundle (`VerifiedBundle.Records`) is a member of. It reads only verified headers, uses the book's own membership rule, and needs the subject's `subject_root` in the bundle: a record of the same book with a lower `seq` (seq 1 for a log subject). The result is empty for a record that is no member. An x-deal-v1 deal declares no `subject_root` (its agreement is its root, #116 Q1), so a deal-book record returns empty; its deal is its `deal_id`. More than one id means the book that sealed the record broke its one-subject rule; the caller decides what to do. `report/` uses it to give each claim of a Result its subject (design note section 4, Readers).

- **capsulectl deal**: in the built-in wording, the "Saying yes also agrees to" line names the timing, the place and a
  named condition with the value in quotes (`the timing "Friday"`), as it names the item, with no colon mid-sentence
  (#1497).
- **capsulectl deal**: on that line, a term's own text can no longer read as another term or start a new line. A quote
  or a line break in a quoted value is written with a backslash, a value usually said without quotes is quoted the
  same way when it holds punctuation or an "and", and a condition named like another term is quoted. An unknown rail or
  currency is always quoted, so a look-alike of a known one shows (#1498).

### Added: a Terms Pack served by the digest of its definition, and the requester's report over the answer (#606)

- `DerivationDefinition` gains `Recipients` (one definition digest granted to several requesters, as a set with `Recipient`), nested `Fields` (a header member or a path into one, such as `statement.generated_at`, which reveals that member only; a path and a field it extends are `ErrInvalid` together) and `Proofs`. With `Proofs`, the answer carries the anchor's signed `cll-checkpoint` and one `cll-inclusion-proof` per record (and the consistency proof when the checkpoint extends an earlier one), and the requester's `RecordResponse` checks them instead of reporting `anchor_inclusion` NOT_CHECKED. Proofs count against the item limit (a holder refuses, for a limit, what the requester's cap would refuse), and a request pinning an exchange half is checked under the artifact's checkpoint. Without `Proofs` an answer is byte for byte what it was, and `testdata/derivation/vectors.json` is unchanged. The holder attests the field values; the proofs show the rows are records of its log at the anchor, never that no row was left out.
- `Book.DerivedInputs` reads a recorded, verified answer to a derivation named by the digest of its definition (it refuses a refusal, a failed answer and a registered token). `Book.ReportFromDerivation` seals the Evidence Result the caller's evaluator returns, after checking that it is a valid Evidence Result v0 whose every claim cites exactly the response record (the full gate, schema and cross-claim rules) and builds one Evidence Bundle with every payload and the `contract-report/v1` extension (`ExtensionContractReport`); `ReportOptions.Derivation` names the pack the evaluator runs and must be the one answered, an answer without proofs is refused unless `AllowUnproven` (then the view title begins `UnprovenInputsTitle`), and calls for one Result seal it once: the machine view and, with the report page, the human view. The Result is the requester's, signed by its own book; the module runs no pack.
- `Book.Doctor` lists the digests of the registered derivations it serves.
- Go only for now: Rust (#746, needed by the Mesh plugin) and Python (#747) have no twin. The interop profile defines no material for a record set (P-13); the proofs use the existing kinds until agent-action-capsule#668 lands.

### Changed: a placed, placed-Close or reproduced record states its time marker on the Capsule, in `evidence_time_marker` (#1330)

- The sealer copies `placement` (`"stated"`), a Close's `placed_records` (n >= 1) and `reproduction` (`"caller"`) from the record header onto the Capsule, in the signed top-level member `evidence_time_marker` (`{"rule":1}` plus the markers), which every withheld bundle shows without any statement or other header content. Books opened with `AllowPlacement` or `Reproduction` also write `{"rule":1}` on unmarked records, so a Capsule without the member is "unknown" (`TimeMarker.Known` false), never "unmarked". An entry, a sent record or a caller-sealed Capsule cannot carry another value; verification refuses a malformed member or one that disagrees with a shown header. New in the root package: `TimeMarkerMember`, `TimeMarker`, `ReadTimeMarker`, `Book.TimeMarkerFor`, `PeerRecord.TimeMarker`; the Rust (`time_marker`) and Python (`evidencebook.time_marker`) ports seal and check the member the same way. Existing records are unchanged. A caller-sealed record (`AppendCapsule`) still carries its header inside its Capsule and shows it in every bundle (evidencebook#1334).

### Added: the UCP adapter reads the `evidence_link` extension (#1353)

- `adapter/ucp` reads the UCP extension member `org.agentactioncapsule.shopping.evidence_link` of agent-action-capsule's design note `docs/interop/ucp-extension.md` on a checkout, an order body, a webhook or a held response. Beside the checks it already ran, it reports whether the member in the AP2 mandate's embedded checkout equals the session's, resolves each capsule the caller supplies (recomputed `capsule_id`, producer signature, and the signing key against the business profile's `record_kids`, each its own row), checks the order's chain to a held completed checkout, and checks a supplied terms file's JSON digest, not its bytes, against the terms capsule's `response_digest`.
- The adapter fetches nothing: capsules, the retained profile and its origin pin (`ucp.profile.origin`), the terms file, the mandate and the held checkout come in the trust policy (`ucp.profile`, `ucp.evidence_link.*`). An input that is not supplied gives `NOT_CHECKED` for that row, never `PASS`. A signature that verifies under a key outside `record_kids` is reported valid but not attributable; without a profile bound to the transaction's merchant origin, attribution is not checked, and a webhook's origin counts only after its own signature verifies. A per-buyer terms reference is checked only when served from the merchant's checkout endpoint origin.
- It compares the mandate's member only: it does not verify the mandate's signature, and it reads only a compact JWS mandate, not an SD-JWT. A message without the member gets the same reports as before.

- Changed result: `adapt ucp` and `adapter/ucp` now report attribution `NOT_CHECKED`, no longer `FAIL`, for an Ed25519 record whose signature and `key_id` verify under a key the merchant profile does not name (capsule-evidence#818, from capsule-evidence's store). The command exits 1 only on a `FAIL`, so a caller that gates on the exit status no longer stops on such a record: require attribution `PASS` to accept a record as the merchant's. An empty `record_kids` member now fails the profile.

### Changed

- `xdealv1.CheckActs`: an act under a standing intent whose verdict's rules did not allow the act on their own now needs the person's signature over its approval digest, whatever the verdict's result says (`ActAuthorization.RulesNotEvaluable`, read by the new `xdealv1.RulesUnevaluated`; u503, Sherlock2's ruling u249, ops evidence-network/inbox.md:703, 2026-11-26, #982). The rules did not allow the act on their own when they were not evaluated, when the checker's own verdict is not `allow`, or when a measured finding (one that names its `check`) is `not_evaluable`. A finding that names no check is a rule the ruleset only declares, and stays out. This holds for verdicts sealed through `deal.Store.Check` too. x-deal-v1 PROFILE §8 states it.

### Added: `deal settle --preimage-file` seals the proof of a Lightning payment the payee received on an x-deal-v1 deal (#1347)

- `deal settle` on what the user received (`--status settled`, `--payment-ref-type ln.payment_hash`) takes `--preimage-file FILE` (or `-` for standard input) and `--received-to NODE_ID`. `Store.Settle` checks the preimage against the payment hash (`dealprofile.PreimageMatches`) before it seals anything, then seals a signed `evidence` record (v0's `body_evidence` with `received_to` and `preimage`) in the holder's journal. The preimage is not in the settle record, the file written to `--out`, the pair the counterparty receives, or any report or withheld bundle; a wrong preimage, a pending leg, a refund or another reference type seals nothing. In the library: `deal.SettleIn.Proof` and `deal.PaymentProof`. The Lightning network itself shows the payer the preimage; this says only what the deal's own records and bundles carry (evidencebook#1347).

### Changed: an x-deal-v1 receipt page carries its countersigned copy (#1015)

- `capsulectl deal report --html` on an x-deal-v1 deal whose report states a countersign rung now writes a page whose file also carries the stored countersigned copy behind that rung (the entry `deal report` already picks: the most records, then the later time) and the countersigner directory rows that named its signer. The page (capsule-viewer#456) fills COUNTERSIGNED only from its own check of that copy: "Countersigned by <name> at <time>, through record <k> of <n>." A deal with no rung writes the page as before. capsule-viewer is repinned to that change.

### Added: a verdict's `received_history` on x-deal-v1 (#666)

- An x-deal-v1 `verdict` body may carry `received_history`: `history_sha256`, the SHA-256 of each History document the rules checker read about the counterparty, and `input_sha256`, the SHA-256 of the JCS form of the checker input's `received_history` member. It binds by digest, never by content (capsule-cli#327, design §5.4), and is read beside v0's closed `body_verdict`, like `nonce`. `xdealv1.VerdictBody.ReceivedHistory` (`ReceivedHistoryDigests`) holds it, and the schema requires it to sit beside `rules` a checker was started on. Its optional `alone_deny: true` marks a verdict that asks (`pause`) over rules that deny, because History alone never makes the verdict NO (capsule-cli#327 design §3, condition 1); the schema allows a pause over a deny only with it. Two positive fixtures outside Appendix A (`received-history/`) and eight negatives cover it. The member is a format door: a reader from an earlier release refuses a verdict that carries it, so readers need this release or later.

### Changed: the deal pages capsulectl draws pass capsule-viewer `verifierHint`, so their Verification section names the command that re-checks the file (#1144)

- `deal report --html` (x-deal-v0 and x-deal-v1) and the composed receipt page pass their own re-check command (`capsulectl deal verify --bundle <file>`, the one their receipt already names) as `verifierHint` (capsule-viewer#532), so a reader of the page sees the command that runs the checks the page does not run. It shows once the pinned capsule-viewer runtime draws a host's hint whether or not a check was left unchecked (capsule-viewer#583).

### Added: `report.View.VerifierHint`, the host's re-check command, which the page's check lists show (#1144)

- `report.View.VerifierHint` passes capsule-viewer's `verifierHint` render option (capsule-viewer#532, #584), so the page names the command that re-checks it; the viewer core names none itself. Empty passes none.

### Changed: report pages and receipts draw with capsule-viewer ed9b0902, the EU AI Act page's six blocks (evidencebook-skills#754)

- `capsulectl/` and `report/` require `github.com/action-state-group/capsule-viewer/go` at main ed9b0902 (was 1bbbec99462b), whose page runtime is built at d600f459. Pages that `capsulectl book report build` and `report.Build` write, and the receipt pages capsulectl-deal writes, now carry it:
  - the EU AI Act compliance page draws its six blocks, among them the pins, the reports, the tiles and one card per obligation (capsule-viewer#953);
  - report pages have one column, one calendar with a line per case day, and tiles sized to their counts (capsule-viewer#947); a case-set page says "left out before judging (not applicable)", says "Not met" where it said "exceptions", folds out-of-scope rows and counts the records a copy shows and those it carries sealed (capsule-viewer#921, #931);
  - a receipt's verifier list says "Each step is signed by the key that made it" where it said "Signed by the agent's device", so the receipt wording pack's digest changes (capsule-viewer#958); the History card capsulectl-book ships stays the go/v0.28.0 module; the receipt header sits on the page background with one edge and no sideways scroll (capsule-viewer#876, #934);
  - the "Checked by" line names capsule-viewer 0.30.1 and its verifier agent-action-capsule 0.17.1 (capsule-viewer#883).

### Changed: a settlement report's receipts draw more of what the copy records (capsule-viewer#435, #444)

- `report/go.mod` and `capsulectl/go.mod` require capsule-viewer/go at bebf078. The x-deal-v0 receipts a settlement report carries (`capsulectl book report build --receipts`) now say how the copy records the payment as settled, checking a Lightning payment proof in the page when the copy carries one, and the amount's size band; who the deal was with and their words accepting the offer, only where the page recomputes them against what the copy sealed; whether each act came after the holder's yes; the sealed report's authority blocks, shown as the holder's own sealed text and not checked by the page; and the deal id, and on an adjudicator's copy the referee its report names. A seller's copy draws the settlement line too.

### Added: window books, a shelf split into one book per time window (#689)

- `ShelfConfig.Window` (`WindowPolicy`: day, ISO week, month, quarter or year, calendar periods in UTC) splits a shelf into one book per window. The window is fixed when the shelf's file is created: a reopen with another policy or none is refused, a file created without one never gains one, and a windowed file is shelf version 3, which older builds and the Rust and Python shelves refuse. A windowed shelf does not take the facts migration. `ReadShelfWindow` reads a file's policy without opening it.
- `Shelf.Current` returns the current window's book, the only one that takes records; `Shelf.Roll` closes ended windows and opens the next ones, empty windows included; `Shelf.WindowBook` and `Shelf.Windows` read them. A window book opens with a `window_open` record naming the previous window's final tree and ends with a `window_close` record and a final checkpoint; a record outside its window, or in a closed window, is refused (`ErrWindowClosed`), and a clock that steps back over a boundary is refused (`ErrClockBehind`). The disclosure policy in force is re-stated at the start of each window, and `Shelf.RegisterDerivation` and the unsigned-ask limit apply across windows.
- `Shelf.Respond` answers from the window book a request's pin names and records the answer in the current window, so an answer's proofs stay inside its window.
- `Shelf.WindowChain` exports a run of closed windows as a `window_chain/v1` document, and `VerifyWindowChain` checks it alone, naming each break (`chain breaks at <label>`, `window <label> not witnessed`). `Book.RecordWindowChain`, `Book.ReportFromWindows` and `VerifyReportCoverage` build and check a contract report over a range of windows, naming every window without its answer. Without witness receipts a chain shows continuity only as the holder signed it, so a holder could re-cut a window and re-sign those after it. Neither check shows that an answer holds every row of its window.

### Added: a window's grace, for a Close over an earlier window (#807)

- `WindowPolicy.Grace` (zero: none) is how long after a window ends its book still takes a close/v1 Close for a period inside it; the window closes, and its final checkpoint exists, when the grace ends. It is fixed when the store is created, must be shorter than the period's shortest length, and a store with a grace is shelf version 4, which builds without grace refuse. A store created before grace opens with none.
- When a window ends, the shelf takes its boundary checkpoint, which the next window's open record names. A window chain (version 2) carries each such window's boundary checkpoint, a consistency proof to its final checkpoint, and every record after the boundary; `VerifyWindowChain` names any late record other than a close/v1 for a period inside the window or an index root, and a record left out. `Shelf.WindowChain` over a window still in its grace returns `ErrInGrace`, naming when it closes. `WindowState` gains `InGrace` and `ClosesAt`. A chain does not show that a holder did not delay a window's boundary past its end, so records placed before a late boundary read as in the window.

### Fixed: a store made by `book window init` alone names its missing artifact store (#1276)

- A book verb that needs the profile's originals, such as `backfill run` with or without `--case-books`, on a store made by `book window init` (any `--period`, `none` included) with no `store init` after it now refuses with its own reason: the profile has no artifact store, `artifacts.jsonl` is missing from its database directory, and, for a store that has never held originals, `capsulectl store init --profile <name>` creates it and keeps the store's window; if the file held the book's originals and was moved or deleted, restore it instead. An `artifacts.jsonl` that is a link to a missing file is refused with its own reason: restore the file or its volume. Before, it failed with the generic "operation failed ... (sensitive details suppressed)". A `--case-books` pass refuses before it creates the case shelf. `book window init` then `store init` remains the setup, and such a store takes case-book backfills; `book window init --help`, the book skill's reference and the window-books design note now say to run `store init` after it, where they said it replaced `store init`.

### Added: a shelf whose windows are its journal, with each deal's book placed in a window (#797)

- `WindowPolicy.Journal` makes a shelf's window books its journal (`journal/<label>`), for a deal holder: the shelf still holds one book per deal, its node and case books, the cadence and book facts. It is fixed when the shelf is created, requires the base `journal`, no grace and no predecessor, and gives shelf file version 6, which earlier builds and the frozen Rust and Python shelves refuse (#844, #845). Such a shelf is created on book facts, so `Migrate` has nothing to do on it.
- `Shelf.Journal` returns the current window's journal book there. `Shelf.JournalView` and `ExistingJournalView` return a `JournalReader` over every journal window in order, with one seq space; `StatusInput.Journals` carries it to a status provider (`StatusInput.Journal` stays the one journal book of a shelf without windows), and `ExistingJournal` refuses such a shelf. Each journal window's fact is a journal fact, decided by the log's kind. The x-deal-v1 receive cache, status provider and per-deal report read the journal across windows.
- `Shelf.Place` places a deal's book in the window holding its agreement's time, with a `window_place/v1` record in that window's journal, and appends the book's first record in the same step, so no roll can leave the deal out of its window's close; a placed book that holds records keeps its window as the deal runs on. `Shelf.Placement` reads it and `Shelf.WindowEnded` says a window book has closed, for a cadence host's `Ended`. A journal window's close is `window_close/v2`, which lists each deal placed in it with the deal book's tree at the close. A chain of journal windows carries, per placed deal, its checkpoint at the close, its latest checkpoint and a consistency proof between them (`ChainWindow.Deals`); `VerifyWindowChain` reads closes of versions 1 and 2, checks each deal's proof and returns each window's `Placed` and `Proved` trees.
- A report over journal windows covers each placed deal too: `Shelf.Respond` answers a pin on a placed deal book's checkpoint from that book, `ReportFromWindows` takes one answer per placed deal, at the tree the chain proves extends its tree at the close (`WindowInputs.Deal` names it), and `VerifyReportCoverage` names a placed deal with no answer, or with an answer at any other tree, an early one or a fork. It returns each covered deal in `ReportCoverage.Deals`, with a line saying the answer covers the deal's whole book through the checkpoint it is anchored at, records after the window included, and the report's limit once in `ReportCoverage.Limit`.

### Added: a JSONL book continues in a windowed store (#808)

- `Book.CloseForWindows` closes a book into a windowed store: a `book_close` record naming the store, then a final checkpoint ending at it, after which the book refuses every append (`ErrBookClosed`). It returns the store's `WindowPolicy`, whose new `Predecessor` (the book's final tree) and `PredecessorPolicy` the shelf keeps (shelf version 5). The store starts at the first whole second after the close (`SuccessorSince`), so its first window is partial (`WindowState.Partial`, and `partial` on the chain's verified window).
- A chain of such a store is version 3. From the store's first window it carries the predecessor (`ChainPredecessor`, built with `ChainPredecessorFromBook`). `VerifyWindowChain` checks its close record, final checkpoint, key, receipts and tree, and names a missing or altered predecessor or a record after its close. A report over the conversion's period names the part before it as not covered.

- `deal report --bundle FILE --withheld` writes the withheld bundle of an x-deal-v1 deal that has payments: each payment record's Capsule keeps its `settlement` member (the payer or payee leg, inside the Capsule's signed identity), which the countersigner now sees; before, every deal with a payment was refused (evidencebook#998).

### Added: `VerifyWitnessReceiptTime` (#819)

- `VerifyWitnessReceiptTime` is `VerifyWitnessReceipt` with the receipt's registration time (its `iat`), when the receipt verifies and carries one. A receipt with no time gives none. A reader uses it to take the time a witness registered another party's stamp, such as an adjudicator's stamp covering a ruling.

### Changed: x-deal-v1 states what agreeing to an adjudicator commits a party to (#898)

- **PROFILE.md.** An agreement that names an adjudicator agrees to answer its `deal_adjudicator_copy/1` request in full. A party that refuses or does not answer leaves the case to proceed without its answer: its book is read only from the copy the other side holds and any copy it opened the case with, and a ruling may go against it, but only on records it signed itself. This is a statement of the existing rule; no record, check or code changes.

- x-deal-v1 is the default deal record format and x-deal-v0 is frozen ([#626](https://github.com/action-state-group/evidencebook/issues/626)): the status lines of `dealprofile/x-deal-v0/PROFILE.md` and `dealprofile/x-deal-v1/PROFILE.md`, and the design note's §2.5, Q6 and Q7, say so. No record, check or vector changes; books sealed under x-deal-v0 stay readable and verifiable, unchanged.

### Added: an x-deal-v1 buyer's intent names the seller by commitment (#1031)

- A buyer's x-deal-v1 `intent` may carry `seller`: the seller's record key as the citing agreement's `counterparty_key` names it (`null` with no layer), and `sha256-jcs-nonce256` commitments of its name and, when given, its domain. The name and domain never appear in the clear; the buyer keeps them and their nonces. `xdealv1.IntentBody` (v0's body plus `Seller`) now decodes every intent, read beside v0's closed `body_intent`, and the schema holds the member to an intent whose `party_role` is `buyer`. `deal.Store.Agree` refuses to cite an intent naming a seller unless the agreement is the buyer's and its `counterparty_key` is `seller.key`. Two positive fixtures (`seller-name/`), six negatives and two authorization vectors cover it. A reader from an earlier release refuses an intent that carries it.

### Added: `xdealv1.CheckAgreedAt`, agreed no later than witnessed (agent-action-capsule#696)

- A deal's `agreed_at` may be later than its first witnessed time, the record time of the holder's own agreement from a witness the agreement names, by at most `xdealv1.AgreedAtSkew` (300 seconds), as agent-action-capsule `spec/standard-history-v0.md` §11.2 "Agreed no later than witnessed" says. A later one returns `xdealv1.ErrAgreedAfterWitnessed`: the deal entry is not well formed. Vectors: `testdata/deal-v1/agreed-at/vectors.json`.

### Added: `xdealv1.ChangesDetails` (#626)

- `ChangesDetails(Record)` exports the test the authorization applies to each journal record between a check and its act. It matches a `detail_change`; a `message` with a counterparty; an `evidence` with a counterparty or `counterparty_facts`; an `intent` that starts a leg or picks the item; and an `agent_move` that is `chose`.
- A writer holding a payment in flight runs it on each journal record it would seal, and refuses one that matches until the payer leg is sealed, so the payment already sent stays authorized. `CheckAuthorizations` uses the same function.

### Added: `xdealv1.CheckActs`, which holds a settled amount to the checked one (#626)

- x-deal-v1 §8 keeps x-deal-v0's authorization rules 5 and 6 unchanged. Rule 5 requires an act's amount and currency to equal the checked ones where both carry them.
- `CheckAuthorizations` reads records, but a settle's leg travels in its Capsule's `settlement` member, which the record does not carry, so it could not compare them.
- `CheckActs(journal, []ActIn{{Record, Settlement}})` runs the same check and also refuses:
  - a leg whose asset code differs from the check's `currency`;
  - a leg whose settled amount differs from the check's `amount_minor`. A payer leg settles its `amount`, and a payee leg settles `received` plus `receive_fee`, and one that states no `receive_fee` is refused.
- Amounts compare as integers at the larger scale, with `amount_minor` at the currency's minor units. A checked amount in a currency with no known minor units is refused.
- `CheckAuthorizations` is unchanged and reads an act with no settlement member.

### Fixed: `xdealv1.CheckActs` holds a refund to its cancel check's `cancelled_amount_minor` (#719)

- A seller's outgoing cancel check records the amount as `cancelled_amount_minor` when it states no `amount_minor`, as x-deal-v0's builder does. A refund leg answering such a check is now held to that amount, by the same rule as any other checked amount: a payee leg settles `received` plus `receive_fee`, and must state the fee.
- `amount_minor`, when stated, is still the amount held to. Only a cancel check is read this way.
- With a `fee_minor` (other than 0) beside it, who bears the fee is not recorded, so the refund owed is not known. No amount is held, and the new `ActAuthorization.AmountNotHeld` says so, never as a match (evidencebook#743 tracks recording who bears the fee).
- An act that cites a check of the wrong kind is now told so before any amount is compared.
- PROFILE.md §8 says the same.
- `deal settle` no longer sends a new refund on a cancel check that states a cancellation fee. It used to build the full `cancelled_amount_minor`, which picked who bears the fee. It now refuses and says why (evidencebook#743). A refund already sent completes, or is written again, with the amount its send recorded, and a note says that amount is not checked.

### Fixed (breaking): x-deal-v1's payment check runs on the payment's own legs beside a refund (#722)

- **The bug.** `xdealv1.PaymentCheck` stopped with reason `refund_cites_offer` as soon as a refund or remedy leg (`reverses`, `remedy_for`) cited the offer's terms leg. A payer who paid too little could seal a 1-unit refund and turn the payment row from failed into not checked.
- **The fix.** The check now runs on the payment's own legs. Refund and remedy legs citing the offer's terms leg take no part, and those not superseded are listed in the new `PaymentResult.NotChecked`. A status row counts them in `check_not_checked`. This follows Steven's ruling on #722.
- A payment leg is now superseded only by a later payment leg answering the same terms leg that AAC's verifier reads beside the offer. Before, a refund, a leg of another terms leg, or a malformed leg carrying `supersedes` could take the payment leg out of the check, which read "not agreed" instead of failed. A refund is still superseded by any later leg of its side.
- **Breaking.** `ReasonRefundCitesOffer` is removed. The payment, status and report vectors are regenerated, with a new case `short-payment-with-refund-fails` and a new status case `payment-refund-not-checked`.

### Added: `xdealv1.StatusProvider.ReportSnapshot` (#626)

- `ReportSnapshot` returns a v1 report, the book pairs it rests on, and each payment row's payment check, all from one read of the shelf. A host that shows the checks beside the report never shows a check the report did not read.
- Rows whose owed is an amount but whose check was not run are listed with why: `not_recomputed`, `no_offer_pair` or `no_acceptor_key`.
- `ReportWithBook` is unchanged and now calls it.

## v0.26.0 (2026-11-21)

Every pull request merged since v0.25.0:

- [#623](https://github.com/action-state-group/evidencebook/pull/623): feat(goose): register the demo node's History card on a service the host names (#620)
- [#655](https://github.com/action-state-group/evidencebook/pull/655): test: parity table of exported Go APIs against Rust and Python, with a CI check
- [#658](https://github.com/action-state-group/evidencebook/pull/658): feat(capsulectl): book card register and card check for History card registration (#624)
- [#614](https://github.com/action-state-group/evidencebook/pull/614): feat(dealprofile): rule 12 counterparty copy withholds answers, tellings, share checks and the close (#613)

### Added: what a rule 12 counterparty copy withholds, as vectors (#613)

- `dealprofile`: PROFILE.md section 6 rule 12 "Copies" now lists every record a counterparty copy
  of a seller's deal withholds so that nothing in it says which of the seller's agent claims were
  authorized (evidencebook#613, following #607): besides the `claim_authority`, the represent
  checks, the evaluations and the unchecked outcomes, every answer to a check (`user_approval`,
  `card_answer`, whatever the answer), every share check (its `repeat_disclosures` and
  `recipient_told_before` count only tellings given with authority), every telling (a
  `disclosure`, or an `action-record/v0` with `disclosed`) and every `close` (its `unchecked_actions` counts the unchecked acts). The
  counterparty's acceptance and platform approval observations stay. The copy says how the deal
  ended from the outcome the close refs, or "not shared" when that outcome is an unchecked one. In a rule 12 counterparty copy of a v0 deal, the
  buyer's "under the seller's terms, pack X" line is no longer shown, since the evaluations that
  name the pack are withheld; the adjudicator copy keeps it. PROFILE.md states this as a known limit.
  New `CounterpartyWithheld` and `RequiredDisclosed` give, for a deal's records, the positions such
  a copy withholds under rule 12 and the ones it must disclose; `check_profile.py` computes the same
  and generates `x-deal-v0/fixtures/counterparty-copy-vectors.json` (twin deals that differ only
  in whether the ordered claim was authorized), which both are checked against. Known limit: an
  act the gate held that the agent did anyway is not in force, so the buyer's copy lacks the steps
  that rest on it (the offer, the buyer's acceptance, a commit) and its end outcome compares the
  delivery with the terms without that offer, as does a later check's `material_fields_changed`
  and a share check in a later deal with the same party (Steven accepted this limit); a buyer who
  knows those steps happened can tell they were not authorized, never why.

### Added: `capsulectl book card register` and `card check` (#624)

- `capsulectl book card register` registers a Standard History card on the transparency service a `--service` file names, signs the statement under the profile's key (which must be the holder key), and writes the statement with its Receipt for the host to keep beside the card; `card check` reports `card_registered` over those statement files under the keys the same service file states. Both call `RegisterCard` and `CheckCardRegistered` (evidencebook v0.25.0, agent-action-capsule `spec/standard-history-v0.md` §13). Registration is opt-in and has no default service: without `--service` nothing is posted. The client speaks one protocol, capsule-anchor's statement registration (`POST /transparency/register-statement`), so a service must answer it. After the post the service may have logged the statement even if the Receipt fails to check; the error then says so and no statement file is written. A pass shows that the card existed by a time and nothing else: `anchor_inclusion` stays `NOT_CHECKED`, nothing shows it is the holder's only card, and the log is append-only, so a registration cannot be withdrawn. `capsulectl/go.mod` requires evidencebook `v0.25.0` (was v0.23.0).

## v0.25.0 (2026-11-21)

Every pull request merged since v0.24.0:

- [#612](https://github.com/action-state-group/evidencebook/pull/612): fix(dealprofile): check_profile.py --regen keeps the hand-written negative fixtures
- [#617](https://github.com/action-state-group/evidencebook/pull/617): feat: register a Standard History card on a SCITT service and check card_registered (#616)

A minor version: the root package gains the opt-in registration of a Standard History card and the `card_registered` check. Nothing existing changes, and nothing registers unless the host configures a service.

### Added: registering a Standard History card (#616)

- Register a Standard History card on a SCITT transparency service, opt-in and with no default service ([#616](https://github.com/action-state-group/evidencebook/issues/616), agent-action-capsule `spec/standard-history-v0.md` §13): `BuildCardStatement` signs a card statement over the card's digest, `RegisterCard` has the host's `CardStatementRegistrar` post it to the service the host chose and attaches the Receipt only when it passes under the relying party's transparency policy (`AttachCardReceipt` checks it, at most 16 per statement), and `CheckCardRegistered` reports `card_registered`. Registration shows that the card existed by a time and nothing else: `anchor_inclusion` stays `NOT_CHECKED`, nothing shows the holder registered no other card, and the check is never a card property or a level. The library reaches no service itself, and the host keeps the statement beside the card.

## v0.24.0 (2026-11-21)

Every pull request merged since v0.23.0:

- [#608](https://github.com/action-state-group/evidencebook/pull/608): feat(dealprofile): seal the seller's verdict on an agent claim apart from the claim (#607)

A minor version: x-deal-v0 gains a record type, `claim_authority`, and a claim shape without a verdict. A checker older than this release refuses a book holding one, so a producer that seals it (evidencebook-deal#244) needs this version. Books and copies made before still verify unchanged.

### Added: the seller's verdict sealed apart from the claim (#607)

- `dealprofile`: a seller's verdict on its agent's claim moves off the claim into a new x-deal-v0
  record, `claim_authority` (`TypeClaimAuthority`, `ClaimAuthorityBody`), sealed right after it,
  so a counterparty copy can carry the claim's words without saying whether the claim was
  authorized (evidencebook#607). `CheckChain` holds section 6 rule 12 on
  the new record, compares the check's `valid_until` with the claim's time, accepts a deal that
  ends at a claim whose verdict is not sealed yet, keeps the claims sealed before (verdict on the
  claim) valid, and refuses such a claim once the deal holds a `claim_authority`. PROFILE.md rule
  12 says what each copy carries. A checker older than this refuses a book holding a
  `claim_authority`. Copies already shared still carry the verdicts they carried. New fixtures in
  `x-deal-v0/fixtures/positive-typed-seller-represent/` and `testdata/chain-vectors.json`.
  Known limit, accepted by Steven: a copy never carries the verdict, but a withheld record keeps
  its place in the log, so counting the withheld records before a claim can suggest, never prove,
  that the claim had no check.

## v0.23.0 (2026-11-21)

Every pull request merged since v0.22.0:

- [#601](https://github.com/action-state-group/evidencebook/pull/601): feat: follow Evidence Request -03 checkpoint_range (AAC go v0.24.0, evidence-request 0.8.0)

A minor version: the module requires agent-action-capsule go v0.24.0, which drops `Subject.Ranged`, so a consumer of this module moves its agent-action-capsule go pin to v0.24.0 with it, and a ranged checkpoints request is now `{"checkpoint_range": [a, b]}`: a requester still sending `{"checkpoints": [a, b]}` is refused `request_malformed`. capsulectl and report pin v0.20.1 and take this release in a follow-up.

### Changed: the ranged checkpoints request is `checkpoint_range` (#595)

- Requires agent-action-capsule go v0.24.0: the ranged checkpoints request is the `checkpoint_range` subject (`SubjectCheckpointRange`, wire `{"checkpoint_range": [a, b]}`) as Evidence Request -03 names it; `{"checkpoints": [a, b]}` is `request_malformed` and `checkpoints` is content-free again. The book answers and verifies `checkpoint_range` as it did the ranged form; the manifest's `subject_forms` stay the profile's six forms (a responder lists no token beyond its profiles', interop profile §11.4.2) and an answered statement still records the form as `checkpoints` (evidencebook#595). `Subject.Ranged` no longer exists upstream.

## v0.22.0 (2026-11-21)

Every pull request merged since v0.21.0:

- [#597](https://github.com/action-state-group/evidencebook/pull/597): feat(dealprofile): x-deal-v1 report relies on the payment legs, and the bundle extension carries them

A minor version: #597 adds `xdealv1` API and vectors; a payment row's `relied_on` now lists the settle legs, so a report differs from v0.21.0's for the same deal, and `BuildReport` now refuses a payment result that does not begin with the offer's digest or names a record the books given do not hold. A report sealed by v0.21.0 still verifies: `VerifyReport` does not recompute rows.

### Added: the payment legs in the x-deal-v1 report, and the `x-deal-v1` bundle extension (#597)

- `xdealv1`: a payment row's `relied_on` in the v1 report lists each settle leg `PaymentCheck`
  read, so a page shows the payment each leg records (evidencebook#588). `BuildReport` refuses a
  payment result that does not begin with the offer's digest or names a record the books do not
  hold. New report vectors in `testdata/deal-v1/report/`.
- `xdealv1`: the `x-deal-v1` bundle extension (`ReportBundle`, `ReportBook`): the sealed report's
  id, the holder's seq 1 agreement and the records the report's rows rely on, as book pairs.
  `StatusProvider.ReportWithBook` returns a report and its book from one snapshot, and
  `VerifyReportBundle` verifies a report with its extension. Vectors in
  `testdata/deal-v1/report-bundle/`.

## v0.21.0 (2026-11-21)

Every pull request merged since v0.20.1:

- [#590](https://github.com/action-state-group/evidencebook/pull/590): feat(dealprofile): x-deal-v1 admit rows take admission pack row ids
- [#593](https://github.com/action-state-group/evidencebook/pull/593): build(capsulectl,report): require capsule-cli v0.1.0-rc45

A minor version: #590 widens what the x-deal-v1 schema accepts and states the `admit` citation rule; no record valid before is refused.

### Added: x-deal-v1 `admit` takes admission pack row ids (#590)

- x-deal-v1 `admit` names admission pack rows as the pack names them (capsule-engine#303): `rows` takes `^[a-z][a-z0-9_-]*$`, the admission pack loader's grammar, so a baseline row such as `owner-signed` is valid; every record valid before stays valid. PROFILE.md states what `tier`, `rows`, `pack_digest` and `card_digest` hold, that a NO, which has no tier, is not sealed as an `admit`, and that an agreement cites a GO, or a LIMIT whose tier holds the deal: a host refuses to seal an agreement whose `admit` is ASK or NO (capsulectl-deal's check is evidencebook-deal#240). Vectors: `testdata/deal-v1/records/admit-rows.json`.

### Changed: capsulectl-book and the report builder build against capsule-cli v0.1.0-rc45 (#593)

- `capsulectl/go.mod` and `report/go.mod` require capsule-cli `v0.1.0-rc45` (the witness fix: `selectedWitness` scopes `PendingWitnessesFor` and delivers older rows first, capsule-cli#590). `capsulectl/go.mod` also requires evidencebook `v0.20.1` (was v0.14.2): agent-action-capsule go v0.23.0, which the bump brings, parses a ranged `checkpoints` subject (Evidence Request -03 as agent-action-capsule go v0.23.0 reads it), and v0.14.2 would have answered it with the whole chain; v0.20.1 answers the positions asked with a consistency proof to the anchor (`TestRespondAnswersARangedCheckpointsRequest`). The bump moves agent-action-capsule go to v0.23.0 and capsule-viewer go to v0.19.2, whose page runtime the committed monthly pages under `report/testdata/presentation` are rewritten with (`EVIDENCEBOOK_UPDATE_PRESENTATION_PAGES=1`: the runtime's version, commit and script hash only). A maintainer's `capsulectl/v0.1.0-rc45` tag on #593's merge commit pairs capsulectl-book with that capsulectl release.

## v0.20.1 (2026-11-21)

Every pull request merged since v0.20.0:

- [#591](https://github.com/action-state-group/evidencebook/pull/591): fix(goose): the mailbox receives a reply over 1 MiB, a poll reports a transport error, and ask prefers history_card/2 (#589)

### Fixed: the Goose reference's mailbox receives a large reply (#589)

- The Goose reference (`python/examples/goose`) reads a relay message up to the base64 of the largest reply a book accepts, where websockets' 1 MiB default closed the connection on a long history's `history_card/1` and the poll recorded an absence. A poll that could read no relay returns `transport_error` and records nothing, and `loop_ask_mailbox` asks `history_card/2` where the asked node's commitment offers it. No Go, Rust or wire change; details in `python/CHANGELOG.md`.

## v0.20.0 (2026-11-20)

Every pull request merged since v0.19.0:

- [#569](https://github.com/action-state-group/evidencebook/pull/569): feat(capsulectl): answer refusals uniformly, the library default (#473)
- [#578](https://github.com/action-state-group/evidencebook/pull/578): docs(design): an untimed deal is counted, local, unless its agreement names a witness (u608, #570, SH-12)
- [#582](https://github.com/action-state-group/evidencebook/pull/582): feat: RespondOptions.OnRefusal reports the decided reason locally; README names policy_declined (#580, #581)
- [#583](https://github.com/action-state-group/evidencebook/pull/583): feat(dealprofile): x-deal-v1 status value carries the first act (#575)
- [#584](https://github.com/action-state-group/evidencebook/pull/584): feat: CheckStaple reads a standard_history/3 staple, in Go, Rust and Python (#579)
- [#586](https://github.com/action-state-group/evidencebook/pull/586): feat(shelf): MCP and A2A entries for Shelf.Receive (#577)

**Consumers: regenerate pinned x-deal-v1 status values.** #583 adds `start.first_act` to every x-deal-v1 status value, so a status value's commitment changes. #583 is the breaking change that makes this a minor version (v0.20.0, not a patch): a consumer that pins or seals status values regenerates them before bumping its evidencebook pin.

**Consumers: refusal reasons.** Anyone parsing `capsulectl-book` refusal reasons now sees `policy_declined` where `not_authorized`, `no_such_subject` or `coverage_unsatisfiable` appeared (#569).

### Changed: capsulectl-book answers refusals uniformly (#473)

- `capsulectl-book` no longer sets `RefusalPolicySpecific`: it follows the library default (`uniform`, v0.14.0), so a refused request is answered `policy_declined` wherever `not_authorized`, `no_such_subject` or `coverage_unsatisfiable` would tell a requester whether the holder has a record for a key it does not hold. A holder's `holder-page --view asked` list shows the sealed code (`policy_declined`) as its reason.

### Added: the x-deal-v1 status value carries the first act (#575)

- `start.first_act` (`{"time": <status time>}` or `null`) is the holder's first `perform` or `settle` record for a deal whose counterparty runs no layer, so a reader of a status opening computes `Start` for such a deal from the fact. Go (`xdealv1.StatusStart.FirstAct`), Rust (`StatusStart::first_act`) and Python (`start["first_act"]`) give it byte for byte; the status vectors gain no-layer cases, and every status value now carries `"first_act": null` or the act, so a status value's commitment changes. A consumer that pins or seals status values (status vectors, status commitments) regenerates them before bumping its evidencebook pin.

### Added: the MCP and A2A entries of Shelf.Receive (#577)

- `Shelf.PushMCP` and `Shelf.PushA2A` (and `PushA2AExtension`) carry a record push and a stamp proof over MCP (the tool `record_push`) and A2A (one Agent Card extension, one `data` part) to `Shelf.Receive`, as `spec/bindings/record-push-v0.md` of agent-action-capsule specifies (evidencebook#577, #461 acceptance 4). Duplicates are acknowledged, gaps and forks answered, and a part's refusal is an answer; a malformed push is an invalid-params error and a receiver fault an internal error, never an answer. Vectors: `testdata/shelf/receive-carriage`.

### Added: a `standard_history/3` staple is read (#579)

- `DerivationStandardHistory3` names `standard_history/3` (SH §11), and `CheckStaple` accepts a staple of it over `full_history`, checking the card with the `standard_history/3` form (`standardhistory.CheckAs`). A book still builds no /3 card, since it holds no shelf facts: the host counts it from a shelf, and `Staple` refuses the token. `standard_history/1` and `/2` are unchanged.

### Added: `RespondOptions.OnRefusal`, the decided reason as a local diagnostic (#580)

- `RespondOptions.OnRefusal` is called once for each refusal `Respond` returns, with the request digest, the reason the gate decided and the reason the refusal carries. They differ only under the uniform refusal policy, which folds `not_authorized`, `no_such_subject` and `coverage_unsatisfiable` into `policy_declined`. It is for the holder's operator: never sealed, replied or served, and no byte of a reply, record or cut changes.

### Fixed: README named the wrong default refusal (#581)

- The README said an unauthenticated request for a protected subject gets `not_authorized`; under the default uniform policy it gets `policy_declined`.

## v0.19.0 (2026-11-19)

### Added: the x-deal-v1 sealed deal report (#461 step 5, PR 5)

- **`xdealv1.BuildReport(books, copy)`** computes one copy of the v1 report at `as_of` (design §9, PROFILE §10). The copy holds:
  - `start`, `settled`, `rows_state`;
  - each agreed row's rowstatus result, `check`, `late` statements and disputes, effective ruling and `relied_on` records;
  - `rests_on`.
- **`xdealv1.StatusProvider.Report(ctx, logID, copy)`** computes the same from a shelf, at the book's checkpoint. `xdealv1.ReportPayload` is its JCS payload, which a host seals with `dealprofile.ReportCapsule`.
- **The card members a page must not misread:**
  - `counterparty_kind` is null ("not stated").
  - `counterparty_proof` is `held`, `not_yet` or `no_layer` (u611).
  - `disputes` has one entry per dispute record.
  - `rulings_unnamed` is shown beside an `open` outcome.
  - `status_fact` says whether the book's last status fact is current.
- **The adjudicator's copy** withholds the rows, the counterparty's prefix, the witnesses, the disputes and the unnamed count.
- **Vectors:** `testdata/deal-v1/report/` and `testdata/deal-v1/settled/`.
- **A payment remedy is not counted yet,** because it needs its own terms leg. A ruled row whose ruling orders a payment reads remedy `not_counted`, never `due` or `not_honoured`, and the deal stays unsettled. `remedy_made` says whether a remedy for the row is held.
- **Snapshot rules:** a report refuses books holding a record timed after `as_of`. From a shelf, it rests on the book's latest checkpoint covering the whole book, and writes nothing.
- **`settled`:** an `agreed` row whose value is `not_met` counts toward it only with a remedy made (Steven's SH-16 ruling).
- **`Shelf.ExistingJournal(ctx)`** is the shelf's journal, or nil when the shelf has none. Unlike `Shelf.Journal`, it never creates one.

- **Added (`dealprofile/xdealv1`):** `VerifyReport` and `ReportPair`. A reader checks a sealed v1 deal report against its deal's first record (design note §9, "Verifying a report"): the report must be signed by the key that signed the agreement at seq 1 of the holder's deal book, of the deal and log the report rests on, and each row's `ruling.against` must be `buyer`, `seller` or `null` (evidencebook#461). The vectors are in `testdata/deal-v1/report-verify/`.

- `report.Build` (`capsulectl book report`) refuses a bundle carrying the `x-deal-v1` extension. An x-deal-v1 deal seals no Evidence Result, and its page reads the v1 deal report instead (#485).

### Changed: x-deal-v1 counts a deal whose counterparty agreed and then went silent (#511)

- **Start rule, design §5.2 step 7.** After `agree_by`, with both agreements joined, an offerer's agreement that has no record time and that the acceptor's book never names is now `started`, `local: true`, `by: null`, where it was `not_started` (Steven, u608: "count it"). The silent side's failure then shows in the status and on the card. A later witnessed time after `agree_by` still gives `not_started`, a naming gives `started` for good, and a timed late agreement that is not named stays `not_started`.
- **Go, Rust and Python** change together: `xdealv1.Start`, `deal::v1::start` and `evidencebook.deal.v1.start`, with the shared `testdata/deal-v1/start` and `report` vectors (a new `agree-then-silent` report case pins that its rows are listed).

- **Fixed (shelf):** `Shelf.CountedPrefix`, and the duplicate path of a receive, now read a sender's records and recorded forks in one read-only transaction (evidencebook#543). A receive that committed between the two reads could give a size and a fork position from different store states, and the x-deal-v1 receive gate reads that prefix.

- **Fixed (`dealprofile/x-deal-v0`):** the reference checker `check_profile.py` reads each schema pattern as Go's validator reads it, RE2 (evidencebook#548). A `$` no longer matches before a final newline, and `\s` takes only RE2's white space. On these inputs its verdicts now match Go's, the Python package's and the Rust crate's. A self-test holds it to the schema-pattern cases of `dealprofile/testdata/parity-vectors.json`.

- **Fixed (`dealprofile/xdealv1`):** `VerifyReport` refuses a report whose `rows`, `report` text, or a row's `relied_on` or late list is null, whose row `owed` is not an object, whose `rulings_unnamed` is negative, or whose `relied_on` record is `witnessed` without a `time` (or has a `time` and is not `witnessed`). Go's round trip had kept these, so a report with null `rows` passed although `BuildReport` never writes one (evidencebook#554).

- **Fixed (`dealprofile/xdealv1`):** `VerifyReport` refuses a report pair whose members are not exactly `record` and `agent_input`. Go's reader also took a member in another case, so a second `agent_input` spelled `Agent_Input` was read in place of the one beside it (evidencebook#554).

- **Fixed (`dealprofile/xdealv1`):** a pair and what it signs are read by their exact member names (evidencebook#559). Go's reader also took a member in another case, including U+017F for `s` and U+212A for `k`, with a later spelling replacing an earlier one. So a pair, its signed Capsule or its signed header could carry a second, unverified spelling that Go read in place of the one an exact or schema-checking reader takes.
  - `VerifySent`, `VerifyBook` and `VerifyReport` refuse a pair whose members are not exactly its own.
  - They read a Capsule's `action_id`, `action_type`, `references` and `agent_input_digest` by exact name.
  - `VerifyBook` refuses a header (or a link, correlation or reproduction in it) carrying a member its type does not have exactly, as `schemas/record-header.schema.json` does.
  - `PaymentCheck` reads a settlement member's `leg`, `sealer_role` and `terms_ref` by exact name.

  The vectors are in `testdata/deal-v1/pair-names/` and `testdata/deal-v1/payment/`.

- **Added (shelf):** `Shelf.StampTime` and `Shelf.StampTimeByKey` give the witnessed time of a stamp of the shelf's own, an x-deal-v1 status time `{"stamp": n}`: the earliest registration time, from the witnesses named, of the shelf checkpoint of tick `n` or a later one. The holder fills `xdealv1.ResolveRow`'s stamps with it for its own books' facts (evidencebook#572).

### Changed: an external-check finding's `limit` and `value` are money-cap amounts (#456)

- The x-deal-v0 external-check result schema and PROFILE now state that a checker MUST send a finding's `limit` and `value` only on a failing money cap (a per-action or rolling spend cap), both integers in minor units of the deal's currency with `value` greater than `limit`, and MUST NOT send them on a pass or on a count or floor rule. The deal card already read them this way; the schema's shape is unchanged, so no record changes schema validity, but a checker that sent them otherwise is now out of profile.

- A history_card/1 or unranged checkpoints answer whose stated `anchor.freshness` is not what the anchor checkpoint commits is now refused, as for the other answer forms, including a stapled history_card/1 (#521).

## v0.18.1 (2026-11-18)

### Fixed: `xdealv1.BookEntry` seals header `record_type` `deal_step`

- Since v0.18.0, `BookEntry` (and so `Receive`'s ruling naming) sealed a deal-book record's header with the payload's own x-deal-v1 type (`statement`, `settle` and so on). Design §3.1 and v0 say `deal_step`, with `epistemic_type` `producer_claim`; the payload's `record_type` says which x-deal-v1 type it is. x-deal-v1's checks, `VerifyBook`, the shelf and the status provider do not read the header's record type, so books already sealed stay readable. A host that queries a deal book by header record type (`Filter.RecordType`) finds `deal_step` from v0.18.1 and the payload's type on records v0.18.0 sealed; read the payload's `record_type` for the x-deal-v1 type.

## v0.18.0 (2026-11-18)

### Added: `BookStatusProvider`, handed the book and journal a stamp gives values for (#461 step 5, PR 4c-2b-1)

- A stamp holds the shelf's lock while it asks a status provider for a book's values. So a provider could not open the book or the journal it describes: `Shelf.Open` and `Shelf.Journal` take that lock.
- `BookStatusProvider.BookValues(ctx, StatusInput{N, BookID, LogID, Book, Journal})` hands over the stamp's tick and the handles the shelf already holds. `Journal` is nil before `Migrate`, and until the host first opens it with `Shelf.Journal`; a stamp never creates it. A provider reads through them (`Query`, `ResolvePayload`, `Sealed`) and through the shelf's lock-free readers, never another `Shelf` method.
- A shelf prefers it to `StampStatusProvider`, which it supersedes, and to `Values`.

### Added: x-deal-v1 status value and `StatusProvider` (#461 step 5, PR 4c-2b-2)

- `xdealv1.BuildStatus(StatusBooks)` builds a v1 deal book's status value (design §8.1). Its contents:
  - the deal's inputs, with no shared identifier;
  - each row's rowstatus input, carrying only the statements invariant A keeps;
  - times as a string, `null` or `{"stamp": n}` (`StatusTime`);
  - when the other side first named each statement;
  - the effective ruling's `against` and the first remedy made;
  - the payment check's result, reason and excluded count;
  - one entry per dispute record;
  - `counterparty_proof_held`.
- `xdealv1.StatusProvider` is a `BookStatusProvider` that gives the profile, link value and status value at each stamp:
  - it reads the counterparty's counted prefix and the adjudicator's case book lock-free (`HeldByDeal`, `CountedPrefix`);
  - it runs the payment check when the host gives the offer's sent pair (`OfferPair`).
- `xdealv1.ResolveRow` is a status row's input as a reader computes it once its `{"stamp": n}` times resolve, recomputing each dispute's `seen_in_time`. A ruling is timed by the earliest naming of its arrival in either book. PROFILE says a receiving library MUST name a counted ruling (#527).
- `Shelf.HeldByDeal(ctx, dealID)` lists the received records of a deal, lock-free.
- A status provider's error for one book no longer stops a stamp. That book keeps its last fact, the error is reported in `TickResult.Unstated`, and the other books' facts are written.
- `testdata/deal-v1/status/vectors.json` holds the cases `appendix-a`, `times-three-cases`, `unwitnessed-then-witnessed`, `carry-forward`, `seen-in-time-resolves` and `carry-forward-lower-bound`. Each case holds the books, the status value they build, and the row results a reader resolves from the fact; those results equal the full books' results.

### Added: x-deal-v1 `Receive` names a counted ruling's arrival; `AfterReceiveProfile`, `Book.AppendAt`, `BookEntry` (#527)

- **`Shelf.Receive` acts on what it took.** On every call, a duplicate included, it calls an `AfterReceiveProfile`'s `AfterReceive(ctx, result, at)` before it returns, once the parts committed (on a proof part's store error too, with the record part's result), and holds only the receive lock while it does. `RecordOutcome.DealID` is the deal the profile read the record as.
- **x-deal-v1 names rulings there.** Its `ReceiveProfile` runs `xdealv1.NameRulings` with `Changes.Grew` and the received record's deal, so a ruling sent again retries a naming that failed.
  - It seals, in the holder's deal book, a `statement` naming each counted ruling of the deal's adjudicator that the book does not name yet. PROFILE §5 now requires this, so a holder's own status reads a ruling whichever way it went and no host can skip it.
  - It builds each statement from a fresh read and appends it with `Book.AppendAt`.
  - It never writes to a book that is not wholly x-deal-v1 (a withheld payload, a lifecycle record); the status value counts that book's ruling unnamed.
  - It reports the record ids it sealed even on an error.
- **The next stamp retries a failed naming.** A `BeforeStampProvider`'s `BeforeStamp(ctx, at)` runs before each stamp, from `Stamp` and from a due `Tick`, outside the shelf's lock and holding the receive lock; its error is `TickResult.BeforeStamp` and the stamp is still taken. `xdealv1.StatusProvider` implements it with `xdealv1.NameAllRulings(ctx, shelf, at)`, `NameRulings` over every v1 deal book, so a ruling that was a deal's last record is named without the host.
- **`rulings_unnamed`** in the x-deal-v1 status value counts the counted rulings of the deal's adjudicator held and named by neither book (no ids; left out at zero), so an `open` outcome never hides one silently.
- **`Book.AppendAt(ctx, seq, entry)`** appends only as the book's next record, and gives `ErrBusy` otherwise. A profile whose record names its own place uses it to build that record from the tail it read. A stored record awaiting its substrate append takes its place first. Every x-deal-v1 deal-book write, a host's own included, uses it, rebuilt on `ErrBusy`.
- **`xdealv1.BookEntry(record, prevRecordID)`** is the entry that seals an x-deal-v1 deal-book record:
  - one payload, the record's JCS bytes, whose digest is the record digest;
  - its record type, with the deal id as the subject;
  - past seq 1, a cites link to the record before it.

## v0.17.0 (2026-11-18)

### Changed: x-deal-v1 `admit`, `check`, `verdict` and `approval` carry a nonce (u528)

- **The leak.** An agreement cites its `admit` by digest, and an act cites its `check`. Neither record held anything the counterparty could not guess, so it could test each possible admission outcome, or check, against the digest.
- **The fix.** `admit` and `check` now carry a required `nonce`: 256 random bits as 64 lowercase hex, fresh per record. So do the `verdict` and `approval` that an act's person's signature reaches. This follows Sherlock2's privacy rule: any journal record whose digest leaves the holder must carry its own nonce or a required salted member. A secret in a record it cites does not count. An `intent` already meets it with its required `sha256-jcs-nonce256` `verbatim_commitment`.
- **Where it is in the code.** The rule is in PROFILE §5 and the schema: any journal record whose digest leaves the holder carries its own secret, and records sent whole are exempt. `xdealv1.AdmitBody.Nonce`, `xdealv1.CheckBody.Nonce` and `check_profile.py` carry it. `xdealv1.NewNonce` draws a nonce from `crypto/rand`, and `CheckAuthorizations` refuses a journal in which two records share a nonce or a `verbatim_commitment`. `xdealv1.VerdictBody` and `xdealv1.ApprovalBody` are v0's bodies plus `nonce`.
- **Refs.** A deal-book record and an offer carry no block `refs`, so a record that leaves the holder cites only through its type's own members.
- **What changes for fixtures.** The Appendix A fixtures and their digests change, and ten negatives are added (nonce, verbatim_commitment, refs and payment_ref placement).
- **Not covered yet.** The Rust and Python x-deal-v1 ports (PR 6) will carry it too.

## v0.16.0 (2026-11-18)

### Added: x-deal-v1 payment check over AAC settlement legs, and `Entry.Members` (#461 step 5, PR 4a)

- `Entry.Members` adds top-level members to the Capsule the book seals for a record, such as a settlement leg. The header does not carry them, and a base-profile name or `evidence_record_header` is refused. `SealSent` puts them on the standalone sent Capsule only, never on the journal record's. `AppendCapsule` refuses them, since its caller seals the Capsule.
- `dealprofile.AssetScale` is the `assetScale` of a deal's `amount_minor` in a currency (it was the History card's internal rule).
- x-deal-v1: an offer whose terms have exactly one payment row carries the settlement terms leg on its sent Capsule (`xdealv1.TermsLeg`). `VerifySent` refuses such an offer without it, and any other `settlement` member. `xdealv1.PaymentCheck` runs a payment row's recomputed check with AAC's `settlement.Verify` over that terms leg and the two sides' deal-book legs. It passes on agreed, settled legs at the terms' amount, fails on a mismatch or on failed, reversed or another amount, and is otherwise not run. It is also not run when a refund or remedy leg cites the offer's terms leg or when the terms have more than one payment row. `RowBooks.Checks` carries a recomputed row's check to rowstatus.

### Added: a status provider is told its stamp, and a record's first covering stamp (#461 step 5, PR 4c-2a)

- `StampStatusProvider` is a `StatusProvider` that also has `StampValues(ctx, n, bookID, logID)`: n is the tick of the stamp it gives values for, the migration's stamp included. A shelf calls it in place of `Values` when its provider implements it, so a status value can name a record its own stamp is the first to cover (`{"stamp": n}`, design §8.1).
- `Shelf.RecordStamp(ctx, bookID, position)` and `Shelf.ReceivedRecordStamp(ctx, bookID, receivedLogID, position)` are the tick of the first fact that covers a record, or that first reaches a received one. They find that fact the same way `RecordTime` and `ReceivedRecordTime` do, and they take no lock, as those do.

### Added: x-deal-v1 first-act gate (Steven, u610 and u611)

- `xdealv1.ReceiveProfile.GateAct` refuses a party's first `perform` or payer `settle` of a deal until the counterparty's stamp proof covers the counterparty's agreement (`CanAct`). It applies on both sides, whether or not a witness is named. A payee leg, a statement and any later act are never gated. When the counterparty runs no layer, the first act goes ahead and is not refused. It is marked unguarded (`GateNoLayer`), and the receipt and the card say the other side sent no stamp proof (u611). PROFILE §8 and design §7 record the ruling, including that the offerer stamps its agreement at once when its first act waits on the acceptor's.

- **`history_card/2`** (Evidence Request -03 §8.1.2, evidencebook#507): the default first question for
  a node with many checkpoints. A card lists the first checkpoint, the checkpoints 1, 2, 4, 8 and so
  on positions back from the anchor and the latest `window` checkpoints in full (agent-action-capsule's `HistoryPositions`), each
  with its receipts and a consistency proof from the entry listed before it. Its size grows with
  the logarithm of the number of checkpoints, and `MaxAnswerItems` does not cap it; `history_card/1`
  lists every checkpoint and is refused past `MaxAnswerItems`. A book answers it to any requester over `checkpoints` or `full_history`, and
  `ResponderPolicy.HistoryWindow` (1 to 64, default 16) is the window it states. `CheckHistoryCard2`
  runs the spec's seven ordered checks, a requester verifies a /2 answer by them, and `Staple` and
  `CheckStaple` carry the card. A `checkpoints` subject with a range `[a, b]` (§8.1.3) is answered with
  the entries from a through b and verified by a requester. The manifest lists the derivation and
  draft -03. `history_card/1` is unchanged. Needs agent-action-capsule go v0.22.0.

### Changed: `report` and capsulectl-book render with capsule-viewer v0.19.1 (evidencebook-deal#220)

- The `report` and `capsulectl` modules require capsule-viewer `go/v0.19.1` (was `v0.18.2`), whose pages verify with agent-action-capsule 0.14.0 and cll 0.4.0. The report-build pages in `report/testdata/presentation/` (`4-monthly-outcome`, `4b-monthly-outcome-informational`, `5-monthly-compliance`) are regenerated with `capsulectl book report build`. Their new text is the viewer's own:
  - the totals note ("These totals count every rule in force…");
  - the month in the outcome report's title;
  - the "of 8" counts and the "Judged" chips;
  - "requirement" in place of "test" on the compliance page, and its numbered notes.
  - Each page still passes 10 of 10 checks.

## v0.15.0 (2026-11-17)

### Changed: checkpointed-local-log go/v0.4.0 (CLL 0.9.0, -02 checkpoint `sub`) (#452)

- The root, `capsulectl` and `report` modules require checkpointed-local-log `go/v0.4.0` (was `v0.3.0`). A checkpoint's CWT `sub` is now the bare log id, so every checkpoint pin changes: `testdata/derivation`, `testdata/standard-history-respond` and `testdata/shelf` are regenerated, and the third-party guide's pins, `sub` values and the invariance request's digest follow. `capsulectl`'s book witness store implements `PendingWitnessesFor`, which the CLL 0.9.0 witness-state contract adds.
- The responder interop program (`test/interop/responder`) writes each `log_keys` identity with the bare log id as `sub`, as the checkpoints it signs now carry (the Python profile verifier installs these as its trust policy).
- The History interop is pinned to agent-action-capsule `f143a18` (`vectors/personal-history-basic-v0` regenerated for the bare checkpoint `sub`, 23 cases): `test/interop/personal-history/main.go` and `testdata/vectors.json` are that commit's `producer/main.go` and `vectors.json`, unchanged (`producer.diff` is removed), and the CI jobs and §6 of `docs/THIRD-PARTY-VERIFIER.md` read that commit. The shelf vectors added on main since are regenerated on checkpointed-local-log `go/v0.4.0`.

- `rowstatus` (new package): `Compute` gives the status of one term row of a deal as of a time, from the two sides' statements and the dates: not reached, not due, no statement, waiting, uncontested, agreed so far, agreed, in disagreement, in dispute or ruled (with the remedy's state), and whether the result is local because a record it rests on has no time. The in-time rule, the single concession, late disputes, withdrawals, conflicting final rulings and dates that hang on a named record are as evidencebook#461 acceptance 6 states. `testdata/row-status/vectors.json` holds the shared vectors. Additive; nothing else reads it yet.

- The entry documents of a shelf log of book facts (#461, `docs/design/461-shelf-facts.md`): a book fact and a journal fact with their salted link and status commitments and openings (`FactOpening`, `Verify`), the stamp entry, the format-switch marker, `EntryID`, and `OpeningsFor`, which says which opening each audience may have. `testdata/shelf/facts/vectors.json` holds the shared bytes. Additive: no shelf writes them yet.

- The whole-shelf handover and its replay (#461, `docs/design/461-shelf-facts.md` §2.7). `Cadence.Handover` hands a reader the holder chooses every entry of the shelf log up to a stamp's checkpoint, the entry documents after the format switch with each book fact's status opening, the book checkpoints the facts carry, the consistency proofs between a book's facts, and the witness receipt the holder holds. `VerifyHandover` replays it under the holder's key and the reader's witness directory: it recomputes the anchor's root from the entries and fails when an entry is held back, a document is left out or changed, a status opening does not open its commitment, a book checkpoint is not the holder's, or a book's facts break their chain (a replaced book). It returns each book's latest fact and status opening, where coverage starts, whether a witness receipt verifies (a shelf with no witness is recomputed and unwitnessed), and the books whose genesis fact is not tied to the old witnessed tree; ties are not handed over yet, so every book is reported untied. Link and journal openings are never handed over.

- The shelf log of book facts (#461, `docs/design/461-shelf-facts.md` §2.4, §2.5 and §4). `Cadence.Migrate` switches a shelf for good. It first closes the file to older builds by moving it to shelf file version 2, then writes `<path>.v1.bak`, a version 1 copy an older build still opens. It then appends the format-switch marker, a genesis fact for each log, and a stamp entry. It can be resumed at every step. After the switch, `Cadence.Stamp`, and the heartbeat `Tick`, append a fact only for a log whose checkpoint grew or whose committed values changed (the `CadenceConfig.Status` provider gives the values), then a stamp entry, so every stamp gets a new checkpoint. A stamp is a cadence tick whose leaves carry its batch. Stamps are therefore recovered, witnessed and used as `standard_history/1` and `/2` anchors as ticks are. `Shelf.Openings` hands out a fact's openings by audience. This build opens shelf file versions 1 and 2; an older build refuses version 2.

- The shelf's journal (#461, `docs/design/461-shelf-facts.md` §2.2 and §3). `Shelf.Journal` opens the journal, a book of kind `journal`, one per shelf, on first use, on a shelf of book facts. A stamp writes it a journal fact when it grew: `size`, `checkpoint_sha256` and `prev_fact_size` are zero in the clear and their true values are inside its status commitment, whose opening goes only to the owner and an auditor. The journal is not one of `Shelf.Books`, has no extent on a `standard_history/1` or `/2` card, and a handover carries none of its openings. `Shelf.Open` and `Shelf.HostLog` refuse the journal's log id, `journal`. A file whose `shelf_logs` table predates the kind gets the table rebuilt, with the same rows, when the journal is first opened.

- The shelf's store of what the other side pushes (evidencebook#461 §3): `Shelf.Receive` takes a record, a
  `StampProof`, or both, each part on its own, and returns the deal ids with records that entered or left their
  sender's counted prefix, those with new fork or checkpoint evidence, and those whose records a held proof
  newly covers (once the records reach its size and recompute its root). A `ReceiveProfile` (in
  `ShelfConfig.Receive`) reads each record and holds the push rule, so the library knows no record format. The
  store acknowledges a duplicate, stores a gap without counting it until it is filled, keeps both records of a
  fork as evidence and ends the counted prefix before it for good (a deletion never undoes it; evidence is kept
  once per position), and bounds record size, records per book and unanswered unsolicited offers (dropping the
  oldest first). Before an offer is dropped the profile's `Answered` is asked, outside the write transaction,
  under a mark of the holder's own books; a mark that moved before the transaction plans the drop again
  (`ErrBusy` after three tries). What unsolicited offers leave behind (the positions of dropped offers, and
  conflicts with their evidence in logs of offers alone) is bounded per sender and in total
  (`ReceiveBounds.MaxOfferEvidencePerSender`, `MaxOfferEvidence`); an offer belongs to no deal, so past the
  bound no row is kept and such a position may later be forgotten. What `Forget` leaves, and conflicts in logs
  holding other records, are kept for good. A record arriving where a deleted record was (`Forget`, or a dropped
  offer) is a fork there, and a deletion returns the proofs reaching it to unchecked. A proof is refused, and
  its evidence kept, when it contradicts a held proof at the same size or the records held; every accepted proof
  is kept. `Cadence.StampProof` builds a proof for an audience and `VerifyStampProof` checks one. `Shelf.Forget`
  deletes a settled deal's records under the holder's `Retention` (by default the life of the shelf, so never),
  leaving tombstones that read as `ErrDeleted`. `CountedPrefix`, `ReceivedRecordOf` and `Evidence` read the
  store without the shelf's lock, so a `StatusProvider` may call them during a stamp; the shelf's handle now
  keeps four connections. Works on version 1 and 2 shelves. `testdata/shelf/receive` holds the store's vectors:
  a test profile, a script of steps with each step's expected outcome, and the store's dump after it.

- Record time (evidencebook#461 §2.6): `Shelf.RecordTime(bookID, position, witnesses)` returns the earliest
  registration time, among the receipts held from the named witnesses (their receipt URLs), of a shelf
  checkpoint covering the first fact of the book whose size covers the position, or no time. `Witnessed` keeps
  every verified receipt in the new `shelf_receipts` table, one per witness with its registration time, the
  earliest kept; a witnessed tick missing there is filled in at the cadence's next open. `Handover` carries every
  receipt held for its anchor, and `VerifyHandover` reports `Witnessed` only for a receipt that gives a
  registration time.

- **`Book.Sealed(ctx, recordID)`** returns a record as it was sealed: its canonical header, its
  Capsule (without signature) and its Producer Envelope, as the store keeps them, in the caller's own
  copies. They are what another party verifies the record by on its own. The x-deal-v1 profile sends
  a deal-book record to the counterparty in this form (evidencebook#461 step 5, design note §8.3).

- **The library calls the x-deal-v1 profile needs** (evidencebook#461, `docs/design/461-deal-profile.md`
  §11.1, PR 1). Each is additive and profile-neutral:
  - `rowstatus.ComputeLate` lists, by index into the input, the statements and disputes the rule
    sets aside as late as of T, beside `Compute`'s result, which is unchanged
    (`testdata/row-status/late.json`, hand-written from the rule).
  - `Shelf.SealSent` appends a sent journal record and returns its standalone Capsule, signed by the
    journal's key, so a record that leaves the shelf whole never shows its place in the journal.
  - `Shelf.HeldFirst` returns every received record at position 1 of a log, across senders and both
    records of a fork, and `Shelf.HeldProofs` every stamp proof held from a sender, re-verified, with
    the records it covers against the counted prefix now (none after a fork at the genesis). Both
    take no lock.
  - `Shelf.ReceivedRecordTime` is a received record's time from the holder's own stamps: the first
    fact whose link value reaches the record's position, and the earliest named receipt covering it.

- A whole-shelf handover now carries the receipt history a reader needs for record times
  (evidencebook#461, `docs/design/461-deal-profile.md` §8.1, invariant C). `Handover.Witnessed` lists every
  shelf checkpoint before the anchor that the holder holds receipts for, with those receipts.
  `VerifyHandover` checks that each is the holder's checkpoint of the shelf log, within the anchor, and
  recomputed by the handed-over entries. The new `VerifyHandoverTimes` gives a book position the record time
  the holder's `RecordTime` gives, even when the earliest receipt is not the anchor's
  (`testdata/shelf/handover/earliest-receipt-not-anchor.json`).

- **A witness's receipts are kept per key** (evidencebook#492). `shelf_receipts` is keyed by
  checkpoint, witness URL and directory key id, so a witness whose directory row lists two keys keeps
  a receipt under each for the same checkpoint, and `RecordTimeByKey` reads each key's own time.
  Before, one receipt per URL was kept and the other key's was lost. Opening a shelf whose
  table has the old key rebuilds it in place and keeps every row; the shelf version is unchanged.
  The handover carries every receipt held, ordered by URL and then key.

- **Record times by witness key id** (evidencebook#461; Steven, #482 Q1, u604: an x-deal-v1 agreement names each
  witness by its verified key id, with its URL only a hint). `Shelf.RecordTimeByKey`,
  `Shelf.ReceivedRecordTimeByKey` and `HandoverTimes.RecordTimeByKey` give the times `RecordTime`,
  `ReceivedRecordTime` and `HandoverTimes.RecordTime` give, with witnesses matched on the key each receipt verified
  under rather than its URL, so a witness that moved stays the same witness. The URL readers are unchanged.

- The whole-shelf handover ties each genesis fact to the old witnessed tree when the holder can
  (evidencebook#461 §2.7): `Handover.Ties` carries, per book, the old witnessed tick's leaf and path, its
  root's position in the shelf log, the cadence checkpoint and its receipts, the old book checkpoint and a
  consistency proof to the genesis checkpoint. `VerifyHandover` checks each tie and fails on one that does not
  verify; a genesis fact without one is still reported in `Untied`.

- **x-deal-v1 acts are authorized as v0's were** (evidencebook#461, `docs/design/461-deal-profile.md` §3.2,
  invariant D; §11.1 PR 2c). `xdealv1.CheckAuthorizations(journal, acts)` holds a deal-book perform or settle to
  v0's rules 5 and 6, through the check it cites:
  - the check has exactly one verdict, the verdict's first approval proceeds, and a deny authorizes nothing;
  - a standing intent answers only a passing verdict, for an action in the allowed in force;
  - one approval authorizes at most one act;
  - a change of identifiers between the check and the act needs a new check.

  Each act's `ApprovalDigest` is defined and binds the check and the card that was answered, and
  `NeedsPersonSignature` marks a person's own approval, which the agent's record key never stands for.
  Vectors: `testdata/deal-v1/authorization/approval-migration.json`.

- **x-deal-v1's Python reference checker** (evidencebook#461 step 5, PR 2e). `dealprofile/x-deal-v1/check_profile.py`
  checks every x-deal-v1 fixture on its own, independent of the Go package: the canonicalization, schema
  and record stages, the agreements against the offer, the dispute and rulings against the agreement, each
  book's links, and that every negative is refused at its stage. CI's `deal-profile` job requires "ALL OK".
- x-deal-v1's schema admits a row's `recomputed` only as `true`: Go already refused `false`, which it
  would not encode back, so every implementation now refuses it at the schema stage (PROFILE.md §1).
  Two negatives pin it and a pattern's `$` as the end of the text (`neg-recomputed-false`,
  `neg-deal-id-trailing-newline`).

- **x-deal-v1 agreements carry the recourse clause** (evidencebook#461; #404). An offer and its agreement name
  `forums`, the forums both sides accept for a dispute. The list is empty exactly when there is no adjudicator,
  which allows no dispute, and the agreement's forums must equal the offer's. `xdealv1.CheckDispute` and
  `CheckRuling` refuse a dispute or ruling outside them, so no forum is picked at dispute time.

- **A standing-intent act rests on a signed first intent** (evidencebook#500, Steven's option b).
  `xdealv1.CheckAuthorizations` returns, for an act a `standing_intent` approval authorizes, the record
  digest of the first intent it rests on (`ActAuthorization.Intent`). The caller refuses the act until the
  person's signature over that digest is held, as for the approval and the `confirm_limits` approvals.
  A `standing_intent` approval with no intent before it in the journal is refused. The approval-migration
  vector gains `intent_signature` per authorized act, and a refused case.

- **x-deal-v1's normative text and fixtures** (evidencebook#461 step 5, PR 2d). `dealprofile/x-deal-v1/PROFILE.md`
  states the record rules the `xdealv1` checks apply: the block, where `deal_id` is present, the record
  types and where each is sealed, the bodies, `seen`, records sent whole, the authorization of acts, and
  the stages a refusal names. `dealprofile/x-deal-v1/fixtures/` holds the integrated design's Appendix A
  deal record by record (both journals, both deal books, the adjudicator's case book, the path settled
  without a ruling, and a declined and a cancelled offer), each with its record digest, and 45 negatives,
  each one positive record with one change and the check and stage that refuse it. `TestFixtures` builds
  and checks them (`EB_WRITE_DEAL_V1_FIXTURES=1` writes them). The Python reference checker for v1 follows.

- **x-deal-v1's receive profile and the coverage gate** (evidencebook#461 step 5, PR 4b).
  - `xdealv1.BookPair` and `VerifyBook`: a deal-book or case-book record travels as its Capsule with its
    signature and key, the header the Capsule commits, and the record the header commits. The Capsule
    comes from `Book.Sealed`.
  - `xdealv1.ReceiveProfile` implements `evidencebook.ReceiveProfile`:
    - `Read` places a book record at its book log and seq, and a sent record in its own one-record log;
    - `Admit` applies EBL's current push rule (design note §8.3), which is not ruled yet (Forms SF-6);
    - `Answered` says whether our agreement, decline or counter-offer cites a held offer;
    - `ProofSender` relates a stamp proof to the counterparty whose agreement opens the log, refusing a
      fork at position 1 and anything but exactly one candidate.
  - `ReceiveProfile.CanAct` computes the gate before a first act of a deal. Whether a first act must wait for
    it is not ruled yet, so the caller decides whether to apply it. The counterparty's agreement must be
    of that deal, signed by the key it expects and citing its offer, and counted now. A held stamp proof
    bound to it must cover it: its book id, its checkpoint key, and its shelf log, which is also the
    log the counterparty's evidence commitment names when one is given.
  - A v1 deal book needs no authenticated indexes, so its log holds the deal's records only.

- **x-deal-v1 records, Go first** (evidencebook#461, `docs/design/461-deal-profile.md` §2.3, §3; §11.1 PR 2a).
  New deals stay x-deal-v0 by default; x-deal-v0 is unchanged and stays readable.
  - **The package:** `dealprofile/xdealv1` defines the ten record types (propose, agree for an agreement,
    decline or cancellation, perform, settle, statement, dispute, ruling, ask, answer, admit), the journal
    overlay (intent, check with `payment_ref`, verdict, approval), `rules_verdict` and the journey overlay.
    The overlays reuse v0's bodies.
  - **Reading a record:** strict `Decode`, and `Encode`, `Check` and `Digest`.
  - **The record checks:** where each record is sealed (deal book, case book or journal), `deal_id` presence,
    `seen` on agreements, and the rows. `CheckAgreement` reads an agreement against its offer.
  - **The schema:** `dealprofile/x-deal-v1/x-deal-v1.schema.json`.
  - **Telling the versions apart:** `dealprofile.Version` says whether a record is x-deal-v0 or x-deal-v1, so a
    reader dispatches on it.
  - **Vector:** `testdata/deal-v1/records/deal-id-presence.json`.

- **x-deal-v1 row inputs and the statements a fact carries** (evidencebook#461 step 5, PR 4c-1).
  - `xdealv1.RowInputs` projects the holder's deal book, the counterparty's counted prefix and the
    adjudicator's case book onto one `rowstatus.Input` per agreed row: the row, the named records by
    `marks`, each side's statements, disputes with `seen_in_time`, withdrawals, rulings and non-payment
    remedies. The payment check and payment remedies follow with `PaymentCheck`.
  - The statements a status fact carries are those `rowstatus` can still read at or after the fact.
    A randomized differential test against `rowstatus.Compute` holds that.
  - Design note §8.1 defines the status value's times: a known time, `null`, or `{"stamp": n}`.

- **x-deal-v1 offers, declines and cancellations travel whole** (evidencebook#461,
  `docs/design/461-deal-profile.md` §3.1, §3.5; §11.1 PR 2b).
  - `xdealv1.Pair` builds the pair a sent record travels as from its standalone Capsule, envelope and
    record: `{"record": <the Capsule with its signature and key_id>, "agent_input": <the record>}`.
  - `xdealv1.VerifySent` checks such a pair on its own:
    - the Capsule and its signature, and that it is a standalone `"<deal_id>/sent"` fyi Capsule;
    - that `agent_input` is the record it commits;
    - that the record is a valid offer, decline or cancellation.
  - Given the offer, a decline must answer it and be signed by the key the offer was sent to, and a
    cancellation by the offer's signer.
  - Vectors: `testdata/deal-v1/decline/vectors.json`.

- **`xdealv1.StartFromBooks`** (evidencebook#461 step 5, PR 3b) derives `Start`'s input from the two deal
  books and computes it. It reads the holder's own book, the counted prefix of the counterparty's book,
  and the offer, each record with its record id and the times witnesses gave it. The offerer's agreement
  has a time only from a witness the agreements name. A record of the acceptor's book names the offerer's
  agreement when its `seen` is that agreement or a later record of the offerer's book; a cancellation
  named before that means not started. With no layer, the holder's first act starts the deal.
  `testdata/deal-v1/start/books.json` holds 23 book-level cases, including a cancellation the acceptor named with none of the offerer's book held, a time from an unnamed
  witness and an empty witness list. Reading the books from a shelf comes with the ReceiveProfile (PR 4).

- **When an x-deal-v1 deal has started** (evidencebook#461 step 5, PR 3a). `xdealv1.Start(StartInput)`
  computes `started`, `awaiting_agreement` or `not_started`, whether the result is local, and what
  started it (`offerer_in_time`, `acceptor_named`, `first_act`, or null while nothing has yet), from the values of design note §5.2: the
  two agreements' match, the offerer's agreement naming the acceptor's, its record time against
  `agree_by`, the acceptor's book naming it or a cancellation first, and, with a counterparty that
  runs no layer, the holder's first act. It refuses inconsistent input, such as a held counterpart
  agreement with an unknown match. `testdata/deal-v1/start/vectors.json` holds 21 cases.
  `StartFromBooks`, which reads these values from the two books, follows.

## v0.14.2 (2026-11-16)

Go module only. Pull request since v0.14.1: #464 (the temporary `outcome_note` record; entry cites its issue #462). Cut for the 2026-11-19 Goose ARD demo.

- **TEMPORARY** x-deal-v0 `outcome_note` record (evidencebook#462; evidencebook#461's computed row status supersedes it): the book owner's own note, sealed after the final close, that the deal did not hold. The History deal entry's `outcome` is `did_not_hold` for a deal whose log holds one (`dealprofile.StandardHistoryDeal`).

## v0.14.1 (2026-11-16)

Go module only. Pull request since v0.14.0: #454 (the `sale_unpost` record; entry cites its issue #451).

- `dealprofile`: a sale's own log takes a `sale_unpost` record, a listing taken down (PROFILE.md section 6, rule 15). Its body is `platform` only, it needs no check, evaluation or approval, and its one `unposts` ref names the live post act of that platform (the latest post on it, not already taken down); a later post makes the platform live again, and a taken-down listing no longer counts in `listing_classes`. It is a record type of its own, not an `unpost` action beside `post`, because an action record rests on a check and an approval and a takedown needs neither; it is refused after `sale_close`. The record type is new, so a verifier that predates it refuses a sale that holds one; a sale without one verifies as before (no `rule_inputs_version` change). New fixtures: `positive-sale-unpost/` and the `neg-sale-unpost-*` negatives (#451).

## v0.14.0 (2026-11-13)

Go module only. Pull requests since v0.13.9: #433 (`uniform` is the default refusal policy, breaking), #432 and #434 (diagnostic page and `report build --diagnostic`), #435 and #439 (pin agent-action-capsule go v0.21.0) and #445 (the `rules_verdict` record).

### Changed: pin agent-action-capsule go v0.21.0; evidence-interop/2 is still refused (#436)

- The module pins `agent-action-capsule/go` v0.21.0, whose `evidencerequest.Profiles` also names `evidence-interop/2`. The book does not implement `/2`, so a request naming it reads as an unknown profile everywhere the book reads a request (answering, `RequestSent`, `CheckStaple`), and the signed refusal's detail still reads `profiles supported: evidence-interop/0, evidence-interop/1`; it is never answered as `/0`.

- `capsulectl book report build`: `--diagnostic` writes a marked diagnostic page for a bundle that fails verification or is incomplete, and the command still exits with the bundle's own failure; the result gains `status_line`, `records`, `records_verified`, `claims_not_evaluable`, `diagnostic` and `diagnostic_reasons` (counts with denominators, no percentage). `--diagnostic` cannot be combined with `--seal` or `--permalink` (evidencebook#111).

- `report`: `View.Diagnostic` writes a marked diagnostic page for a bundle that does not verify (title, banner and card block say so; the viewer draws its failed-bundle callout), with no permalink and no seal; `Page.Failure` returns the error the bundle earns. `Page` carries `Records`, `RecordsVerified` and `StatusLine`, counts with denominators and no percentage. `Build` runs pre-publish page checks (no foreign script, pinned inline scripts, a chart text alternative, the core runtime, language, viewport, title and print stylesheet) and writes nothing when one fails; a chart view without a `description` is now refused (evidencebook#111).

### Changed (breaking): `uniform` is the default refusal policy (#225, #206 row 8)

- An empty `ResponderPolicy.RefusalPolicy` now means `RefusalPolicyUniform`: a responder answers `policy_declined` wherever a more specific token (`not_authorized`, `no_such_subject`, `coverage_unsatisfiable`) would tell a counterparty whether the holder has a record for a key it does not hold. The manifest declares `refusal_policy: "uniform"` for the zero value. `RefusalPolicySpecific` is an explicit operator opt-in. To keep the old answers, set `ResponderPolicy{RefusalPolicy: RefusalPolicySpecific}`. Rust and Python change the same way (see their changelogs).

### Added: x-deal-v0 `rules_verdict` record, the party's own overall rules word (#444)

- x-deal-v0: a deal-level `rules_verdict` record carries one word (`met`, `not_met`, `unknown` or `out_of_scope`), the pack's `pack_digest` and, only for a published pack, its `pack_id`. At most one per deal, sealed after the final `close` and confirming it (a late record like evidence). It carries Steven's ruling for evidencebook-deal#191 (Buzz 8b6aaecf) and adds no meaning beyond it: the word is never derived here, re-run, counted or combined. Go (`dealprofile.RulesVerdictBody`), Rust (`RulesVerdictBody`), Python names, the schema, `check_profile.py`, fixtures and vectors carry it.

## capsulectl/v0.1.0-rc39 (2026-11-06)

capsulectl-book only; no library tag.

### Changed: capsulectl-book `v0.1.0-rc39`

- `capsulectl/go.mod` and `report/go.mod` require capsule-cli `v0.1.0-rc39` (the version this release pairs with). No change to the plugin since `capsulectl/v0.1.0-rc38`: it exists so the plugin pairs with the new capsulectl release, whose install check refuses a plugin built for another one.

## capsulectl/v0.1.0-rc38 (2026-11-06)

capsulectl-book only; no library tag.

### Changed: capsulectl-book `v0.1.0-rc38`

- `capsulectl/go.mod` and `report/go.mod` require capsule-cli `v0.1.0-rc38` (the version this release pairs with). It also carries what merged since `capsulectl/v0.1.0-rc37`: #415, #418 and #420 (the conduct refusal) and #403 (`book bundle-diff`), below.

### Added: `capsulectl book bundle-diff` renders one history at two disclosure levels (#403)

- `capsulectl book bundle-diff --higher A.json --lower B.json [--checkpoint-key HEX]` reads two held bundles of the same log and lists the records and payloads the lower one drops (`DiffBundles`). It reads files only: no profile, nothing is sealed.
- It refuses a bundle that does not verify, bundles of different logs or signed under different checkpoint keys, a `--checkpoint-key` that did not sign them, and a `--lower` that discloses something `--higher` does not (it is then not a lower level).
- Only records and payloads are compared: an interval-coverage leaf whose header a bundle does not carry is not, and the verb does not detect a fork.

### Changed: `capsulectl-book` requires `evidencebook` v0.13.9 (#415, #418, #420)

- The conduct refusal now covers every record type, not only a Result: `bundle`, `disclose`, `permalink` and a Close's `--bundle-out` refuse an observation or an evidence_request that cites a conduct pack. `book respond` hands the pack list to the book, so a record that cites one is refused as an unknown id is.

## v0.13.9 (2026-11-06)

Go module only. Pull requests since v0.13.8: #427 (`external-check-input/v0` carries `received_cards`; `external-check-result/v0` may carry an unsealed `notice`) and #428 (how the deal check treats them). The `capsulectl-book` entries pending in `changelog.d/` (#425, #424) and the Rust entry (#426) belong to those packages' own releases.

### Added: `external-check-input/v0` carries `received_cards`; `external-check-result/v0` may carry an unsealed `notice` (evidencebook-deal#166)

- `dealprofile/x-deal-v0/external-check-input-v0.schema.json` allows an optional top-level `received_cards`, a non-empty array of the cards the host received about the deal's counterparty, each with its JSON values, numbers and key order as received, given only to the profile's own rules checker. `external-check-result-v0.schema.json` allows an optional `notice` (`{line}`), the checker's one-line reading of those cards for the person.
- Neither is sealed or shared. Nothing derived from the cards may reach any other member of the result (the sealed verdict, findings, tier, grade, ruleset id and definition digest), and an unreadable card is never a refusal. A host sends no `received_cards` until its checker accepts the member (the input schema is closed), and a checker prints `notice` only when it was given cards, so a deal check and a checker that do not use them behave as before.

### Changed: the deal check seals the run given no cards; `received_cards` go to a second run read for `notice` alone (evidencebook-deal#166)

- `dealprofile/x-deal-v0/PROFILE.md` and `external-check-input-v0.schema.json` state how the deal check treats `received_cards`: the sealed result comes from a run of the checker given no cards, and when that run was evaluated, a second run given them is read only for its `notice`, so nothing a card could change reaches a sealed result. No schema member changes.

## v0.13.8 (2026-11-06)

Go module only. Pull requests since v0.13.7: #415 (capsulectl refuses a conduct Result in a bundle), #419 (`DiffBundles`), #420 (the conduct refusal for every record type, `Book.Respond`, and the workspace default).

### Added: `DiffBundles` lists what a lower disclosure level drops (#403)

- `DiffBundles(higher, lower)` verifies two bundles of one history and lists the records whose header the higher discloses and the lower does not, the payload digests the lower leaves out, and anything the lower discloses that the higher does not (`Extra`, so a bundle that is not a lower level of the other is not mistaken for one). A level is a scoped bundle; the difference is read from what the two bundles carry, not from a policy. Interval-coverage leaves whose header the bundle does not carry are not compared, and only records and payloads are compared, not a bundle's other extensions. A bundle that does not verify, whose anchor is not authenticated, or that comes from a different log than the other is `ErrInvalid`.

### Added: `capsulectl-book` refuses a conduct pack's records in a bundle (#414, #418)

- `bundle`, `disclose`, `permalink` and a Close's `--bundle-out` hand the book the private conduct pack ids, so a bundle that would carry a record citing one is refused with the book's `ErrInvalid`, and no bundle is written. The ids come from `packs/*/pack-source.yaml` in the current directory with `scope.kind: conduct` (read as `pack_id`, version cut at `@`), and from the pack ids in `<profile database>/book/conduct-packs` (one per line; blank lines and `#` comments skipped); a pack source that cannot be parsed, a conduct source without a `pack_id`, or an unreadable list also refuses. Run from a directory with no `packs/`, the verb prints a warning on stderr that no workspace conduct packs were read (the list file still applies). For a Close, the Close is already sealed when its bundle is refused, and a conduct record just outside the window (an edge record) is left out of the bundle instead. There is no owner-copy path: the CLI bundles only for others. The kind is local policy; no record, Result or compiled output changes.
- Until `capsulectl` requires an `evidencebook` release with the library change of #418, the book itself still checks only `evidence_result` records.

### Changed: the conduct refusal covers every record type (#418)

- `Book.Bundle` and `Book.StandardHistoryBundle` now refuse, for anyone but the owner, any selected record whose `subject_ref` names a listed conduct pack, whatever its `record_type` (an `observation` or an `evidence_request`, not only an `evidence_result`), and any record whose statement holds a `contract_ref` member, at any depth, that names one. This replaces the `evidence_result`-only check of #412. `ErrInvalid` names the record type and pack. The pack ids are still the ones the caller lists in `ConductPacks`. No record, Result or compiled-output member changes.
- `RespondOptions.ConductPacks` is the same list for `Book.Respond`: a record that cites a listed pack, whatever its type and whoever sealed it, is treated like the holder's other private records (`neverServed`). No subject form or derivation serves it, and a request that names it gets the refusal an unknown id gets, where a conduct Result was served digest-only before. An exchange named by its id, and a lapsed retention commitment on it, are refused the same way. A correlation holding one serves the rest. `A2AOptions` and `MCPOptions` take the same `ConductPacks`. A pack id holding `@` or empty is refused with `ErrInvalid`, as for a bundle. Built-in derivations read only servable records, so they leave it out too. The kind is local policy: no record changes.

## v0.13.7 (2026-11-05)

Go module only.

### Added: carry witness receipts in a bundle (#397)

- `BundleRequest.Witnesses` and `BundleRequest.WitnessDirectory`: the witness receipts (`checkpoint.witnesses` entries: `ts_url`, `entry_hash`, `receipt_b64`, `leaf_index`, `tree_size`) for the anchor pinned by `At` (required with them), and the directory they are checked under. `Book.Bundle` checks each receipt against the anchor's signed checkpoint before building and refuses (`ErrInvalid`, nothing written to the book) a receipt that does not verify, one with a member besides the five or non-canonical base64, any receipt without `At` or a directory, and more than `MaxReplyReceipts`; it then carries them in `checkpoint.witnesses`. With this a bundle can carry the receipt a reader needs before it counts an unavailable-window statement as registered, with no edit of the bundle JSON; a reader still checks the receipt under its own witness directory.

### Added: a bundle for anyone but the owner refuses a Result that cites a listed conduct pack (#412)

- `BundleRequest.ConductPacks` lists the pack ids the book's owner holds as conduct packs (`scope.kind: conduct`, private to the owner). `Book.Bundle` refuses, with `ErrInvalid` naming the Result and pack, a bundle whose selected set (root, closure or `Include`) holds an `evidence_result` that cites one, in its `subject_ref` or any claim's `contract_ref`, and so does a Result sealed with its header inside its capsule anywhere in the carried interval. `StandardHistoryBundleRequest.ConductPacks` applies the same refusal to a handover. `BundleRequest.OwnerCopy` marks a bundle that stays with the owner, which may carry it. Only `evidence_result` records are checked, and only for pack ids the caller lists. The kind is local policy: no record, Result or compiled-output member changes. The `capsulectl` wiring (a local list of private pack ids) follows once `capsulectl` pins a release that has this field.

### Added: reconcile failed exchanges by outcome (#205)

- `Half.Failed` marks the record of an exchange that did not complete. `ReconcileHalves` pairs a failed half with its counterpart on the exchange id as before, then decides the pair by outcome: two failed halves are `MATCHED`, a failed half against a served one is `CONFLICTING`, and the content check runs only on two served halves. A served pair is classified as before, except that served halves sharing an exchange id now pair by request digest first, whatever the input order (evidencebook#205). `ReconcileInput.OwnFailed` and `PeerFailed` name the records `Book.Reconcile` treats as failed, since a header carries no outcome. Pairing prefers a half of the same outcome, so a failed attempt and a served retry of one exchange id never swap partners.

### Added: hand a standard_history card's material, and recompute its counts (#211)

- `Book.StandardHistoryBundle` (and `Cadence.StandardHistoryBundles`, one per committed log): the `evidence-bundle/v2` of a book's records from seq 1 to a checkpoint it issued, as `spec/standard-history-v0.md` §6 "Handing the material" (SH-3) carries it, with no new member. `StandardHistoryBundleRequest.Disclose` is the host's share gate: a record it refuses still travels as a capsule with its header and payloads withheld, so coverage can be shown without the record; a record whose caller sealed its header inside the capsule cannot be refused (`ErrInvalid`).
- `CheckStandardHistoryMaterial`: reports the card's six properties and recomputes the counts over the card's own window from the handed bundles. `counts_recompute` is `PASS` or `FAIL` only when coverage is shown for the anchor's log and for every other log the anchor commits (interval coverage and per-record membership established from seq 1 to the committed extent, anchored at the committed checkpoint), the anchor's time is the checkpoint's own, no record's header is withheld, and the host's `DealMapping` read every member it needs. A partial handover, a withheld member (`ErrMaterialWithheld`) or an anchor that commits its logs through a salted or sparse tree (SH-10, which a cadence tick's anchor does) keeps it `NOT_CHECKED`, never `FAIL`.

### Added: seal and read unavailable-window statements (#223)

- `Book.SealUnavailableWindow` seals the book's signed statement that it was unavailable from `start` to `end`, for a `reason_class` of `flood`, `maintenance`, `outage` or `other_declared` (record type `unavailable_window`; signature: Ed25519 over the JCS of `end`, `reason_class` and `start`, the profile of agent-action-capsule's `unavailable-window.json`). It is registered once a checkpoint covering it carries a receipt from a transparency service the reader accepts as independent; the host obtains and attaches that receipt (this package has no input to attach one to a bundle yet).
- `VerifiedBundle.UnavailableWindowStatements` reads the statements out of a bundle `VerifyBundleAnswer` accepted, with each receipt's attested time under the reader's witness directory; a receipt made under the responder's own key is never independent. `Book.ShowAbsence` shows a recorded absence beside them through agent-action-capsule's `evidencerequest.DisplayAbsence`: "no answer; holder states unavailability" with the class, the stated period and "stated afterwards" when registered after the waiting window closed, never a refusal and never proof of an attack. The absence record and any retention commitment are unchanged. `UnavailableWindowText` is the wording a person is shown.
- The vendored request vectors gain `unavailable-window.json`; all 16 display cases run against a requester's book.

## capsulectl/v0.1.0-rc37 (2026-11-05)

capsulectl-book only; no library tag.

### Changed: capsulectl-book `v0.1.0-rc37`

- `capsulectl/go.mod` and `report/go.mod` require capsule-cli `v0.1.0-rc37` (the version this release pairs with). It also carries what merged since `capsulectl/v0.1.0-rc36`: #407, below.

### Changed: capsulectl-book vendors the History card module from capsule-viewer `v0.18.3`

- `capsulectl/internal/book/assets/standard-history` is now the module of capsule-viewer `go/v0.18.3` (it was `go/v0.18.2`): the PRIVATE notice is a rounded, bordered box like the card's other boxes, and "Which checks ran" has a gap under the "How this page was checked" line (capsule-viewer#298, PR #299). Layout only; no wording or contract change.

## capsulectl/v0.1.0-rc36 (2026-11-05)

capsulectl-book only; no library tag.

### Changed: capsulectl-book `v0.1.0-rc36`

- `capsulectl/go.mod` and `report/go.mod` require capsule-cli `v0.1.0-rc36` (the version this release pairs with; capsule-cli#547, #549, #552). capsulectl-book's code is unchanged, and it keeps vendoring the History card module of capsule-viewer `go/v0.18.2` (`capsulectl/go.mod` still requires capsule-viewer `v0.18.2`).

## v0.13.6 (2026-11-04)

Go module only.

### Added: the verdict's `rules` body records the pinned pack's kind (#394)

- The verdict record's `rules` body gains an optional `kind` (an open string, schema `x-deal-v0`): the kind of the pinned pack (`deal`, `conduct`, or a later one) as the profile's pin stated it when the check ran. A reader shares a pack with a counterparty only for the exact kind `deal`; a record without `kind` names none. Go `VerdictBodyRules.Kind`, the Rust `VerdictBodyRules.kind` and the vendored Python and Rust schemas follow (evidencebook-deal#146).


## capsulectl/v0.1.0-rc35 (2026-11-04)

capsulectl-book only; no library tag.

### Changed: capsulectl-book vendors the History card module from capsule-viewer `v0.18.2`

- `capsulectl/internal/book/assets/standard-history` is now the module of capsule-viewer `go/v0.18.2` (it was `go/v0.10.0`): the "Everything on the card" fold-out has the same gap under the card as the other sections (capsule-viewer#283), checkpoint times show to the minute (capsule-viewer#281), and the other card changes since 0.10.0. `capsulectl/go.mod` and `report/go.mod` require capsule-viewer `v0.18.2`, and the committed monthly pages under `report/testdata/presentation` are rewritten with its runtime (`CAPSULECTL_UPDATE_PRESENTATION_PAGES=1`; bundles unchanged). This ships with the next capsulectl release.

### Changed: capsulectl-book `v0.1.0-rc35`

- `capsulectl/go.mod` and `report/go.mod` require capsule-cli `v0.1.0-rc35` (the version this release pairs with; a rules-checker pin may state its pack's kind, capsule-cli#545). capsulectl-book's code is unchanged besides the History card module and the pins above.

## v0.13.5 (2026-11-04)

Go module only.

### Docs: for currency BTC, `amount_minor` counts millisatoshi (#385)

- x-deal-v0 (PROFILE.md sections 3 and 11 and the `currency` descriptions in the schemas, Go, Python and Rust copies): for currency `BTC`, `amount_minor` counts millisatoshi (10^-11 BTC), shown as "N msat". `dealprofile.MinorUnits("BTC")` stays unpriced. Description-only; validation is unchanged.

### Fix: `StandardHistoryDeal` prices a BTC deal in msat (#388)

- A deal whose check states currency `BTC` is no longer refused as unpriced: its entry is `{value: amount_minor, assetCode: "BTC", assetScale: 11}` (10^-11 BTC = msat; the settlement-records draft's own example). The scale comes from an explicit table (`historyAssetScales`), not from `MinorUnits`, which still has no ISO 4217 minor units for BTC. The Python and Rust copies match. The card keeps BTC as its own currency row and never sums it with fiat. Other codes with no ISO 4217 minor units stay refused as unpriced.

## capsulectl/v0.1.0-rc34 (2026-11-04)

capsulectl-book only; no library tag.

### Changed: capsulectl-book `v0.1.0-rc34`

- `capsulectl/go.mod` and `report/go.mod` require capsule-cli `v0.1.0-rc34` (the version this release pairs with; a mistyped top-level command now names itself, capsule-cli#543). capsulectl-book's code is unchanged; the release ships with capsulectl-deal `v0.1.0-rc34`, which prices a Lightning (BTC, msat) deal on the standard-history card (evidencebook#388, library `v0.13.5`).

## capsulectl/v0.1.0-rc33 (2026-11-03)

capsulectl-book only; no library tag.

### Changed: capsulectl-book `v0.1.0-rc33`, on capsule-viewer `v0.18.1`

- `capsulectl/go.mod` and `report/go.mod` require capsule-cli `v0.1.0-rc33` (the version this release pairs with) and capsule-viewer `v0.18.1`. The committed monthly pages under `report/testdata/presentation` are rewritten with the v0.18.1 runtime through `book report build` (`CAPSULECTL_UPDATE_PRESENTATION_PAGES=1`; bundles unchanged), so evidencebook-deal's copy of these pages matches; the release ships with capsulectl-deal `v0.1.0-rc33`.

## v0.13.4 (2026-11-02)

Go module only.

### Added: the disclosure policy, `policy-change/v1` and `Doctor` settings rows (#156)

- The disclosure policy (#156): `DisclosurePolicy` is the `policy` member of loop's `disclosure-policy/0` file, shipped as "Action State default v1" for a person (Muse) or a node (Mesh), with the settings window, standard history, staple, more-than-standard, receipt, unsigned-ask rate limit, under-contract scope and asked-of-you log retention, and the never-list as fixed text. `Book.AdoptPolicy` and `Book.ApplyPolicyChange` seal it: a `policy-change/v1` block (base policy digest, round, changed fields, `then[]`) becomes one `disclosure_policy` record per field, a change composed against another round is refused `ErrStaleRound`, and one that names a never-list item is refused `ErrNeverList`. A policy record is never served, by any subject form or derivation. A book that holds a policy applies its standard-history, receipt and unsigned-ask switches in `Respond` whatever `SharePolicy` the caller passes; asks of askers that do not sign share the weekly limit, except the public checkpoints. `DisclosurePolicy.Rows` is the settings page, and `Doctor` reports the same rows (`setting_*`) for a book that holds a policy, answers under it, and takes `DoctorOptions.As` (`stranger` or `signed`). `SharePolicy.StandardHistory` switches `standard_history/1` off (`derivation_unsupported`). The probe's standard-card line now states the card's window instead of the deal total.

### Changed: capsulectl-book `book result build` enforces a calibration claim's evidence rule (#376)

- A `calibration` claim must cite exactly one distinct `calibration-summary/v1` record and otherwise only `human-rating/v1` records (evidence-result-v0 section 4.1), read from each cited record's `record_version`; a claim that cites no summary, two, or a record of another kind is refused. A cited record with no disclosed body is checked for presence only, and the one summary must be disclosed. `testdata/result` vendors the three negatives that need the cited records (`neg-calibration-without-summary`, `-two-summaries`, `-cites-other-record`, aac 09c8b866), and `TestResultVectors` runs them through the walk.

### Changed: capsulectl-book `v0.1.0-rc32`, and the monthly fixtures cite their weeks' calibration records (#168)

- `capsulectl/go.mod` and `report/go.mod` require capsule-cli `v0.1.0-rc32`, whose `evidence-result-v0` schema has the `calibration` claim type (agent-action-capsule#552); `capsulectl/go.mod` requires `report` at the main commit 976f311 and so capsule-viewer `v0.12.0`, which the committed pages are written with (the capsulectl workflow had not run since the pages were rewritten for it, #357, so `TestReportBuildGoldens` was failing on main); `report/go.mod` also requires evidencebook `v0.13.3`, so `report.Build` verifies the book-form Result root `book result build` seals. `capsulectl/internal/book/testdata/result` vendors the schema-visible calibration vectors from that commit (`pos-example-org-calibration-result`, `neg-calibration-with-close-body`, `neg-out-of-scope-on-calibration-claim`); the three negatives that need the cited records are vendored with the book's check of a calibration claim's evidence (#376).
- `report/testdata/presentation/{4-monthly-outcome,5-monthly-compliance}` are regenerated through `capsulectl book result build` and `disclose` (a Result root of the book form, 36 and 19 claims): each Result carries a `calibration` claim per week with a blind sample, citing that week's `calibration-summary/v1` and the `human-rating/v1` records of reports its requirement claims cite, and the bundle discloses them. One week has a rating that differs from the judge and one a shortfall (drawn > rated); the last week has no sample and no claim. Pages and snapshots are rewritten.

### Fixed: a disagreeing reconcile Result counts as undecided (#212)

- x-deal-v0's `standard_history/1` deal entry (PROFILE.md section 11) counts a deal whose reconcile Result has a `not_met` claim as `undecided`, not `did_not_hold`: halves that disagree do not show which side failed (evidencebook#212). Go, Python and Rust change together.

### Docs: admit a Mesh node on path 5 (capsule-engine#273)

- docs/GUIDE.md path 5 gains "A Mesh node": `Example (Staple)` now reads the Mesh node's checked
  `inference-service-history/0` answer with capsule-engine's `admission.InferenceServiceHistoryCounts` and evaluates
  `admission-node-baseline@1` (`testdata/admission-node-baseline/`) for a GO and a LIMIT, showing per-property rows and
  no score (capsule-engine#273).

### Docs: Path 5, admit a peer (#189)

- docs/GUIDE.md gains Path 5, admit a peer: verify the staple, evaluate the admission pack with capsule-engine's
  `admission.Evaluate` (go/v0.3.0) and seal the decision's block with `Book.Append`. `Example (AdmitAPeer)` runs
  `admission-baseline@1`'s fixtures (`testdata/admission-baseline/`, listed in VECTORS.md) for a GO, an ASK with its
  recorded request and a LIMIT after a refusal. The root module requires capsule-engine/go v0.3.0, for that Example
  only (evidencebook#189).

### Changed: capsule-viewer `go/v0.13.0`, and the monthly pages are regenerated with it (evidencebook-skills#73)

- `capsulectl/go.mod` and `report/go.mod` require capsule-viewer `go/v0.13.0` (capsule-viewer#238), whose release notes (https://github.com/action-state-group/capsule-viewer/releases/tag/go%2Fv0.13.0) list all the changes the pages pick up; the reason for this bump is #238, which no longer counts a calibration claim in the roll-up header. `report/testdata/presentation/{4-monthly-outcome,4b-monthly-outcome-informational,5-monthly-compliance}/page.html` are rewritten with it; the Results and snapshots are unchanged.

## v0.13.3 (2026-11-02)

Go module only.

### Docs: the Mesh node's History in the guide (#322)

- Guide path 4 derives and checks the Mesh node's `inference-service-history/0` History in a CI-run Rust example (`rust/interop/tests/mesh_history.rs`) with agent-action-capsule's `inference_history`, under the definition a Mesh node serves. The Go Example still stops at the node's `history_card/1`: this module pins agent-action-capsule go v0.19.0, before the Go reader (v0.20.0); checking the History there is #347. No change to the Go module's API.

### Changed: Book derives record order from its log (#219)

- `Book` no longer keeps a separate list of record ids beside its log of records; the log is the one source of record order. No behavior change.

### Changed: `Cadence.HistoryCard` is bounded like a Book's card (#354)

- `Cadence.HistoryCard` returns the new `ErrOverLimit` when the card would list more than `DefaultMaxAnswerItems` (10,000) ticks, about 35 days at the default 5-minute interval, the cap a Book's responder applies (a Book's own card over it is a refusal, `Book.Staple` reports `ErrInvalid`). Before, the card grew without bound at about 288 entries a day. A longer-lived cadence staples its `standard_history/1` card (`Cadence.StandardHistoryAnchor`), which counts and does not list ticks. The card's form and `CheckStaple` are unchanged.

### Changed: capsulectl-book `v0.1.0-rc31` pairs with capsulectl `v0.1.0-rc31`

- `capsulectl/go.mod` and `report/go.mod` require capsule-cli `v0.1.0-rc31`; capsulectl-book
  `v0.1.0-rc31` pairs with capsulectl `v0.1.0-rc31` and carries `book report check` without the signing
  secret (#324, #349) and `SOURCE_DATE_EPOCH` for scratch books (#330).

### Fixed: capsulectl-book `book report check` no longer needs the profile's signing secret (#324)

- `book report check` no longer reads the profile's signing or checkpoint signing key, so a profile with no key file, a
  missing one or a key no `trusted_keys` holds answers `match` or `mismatch`.

### Added: `report.View.Charts` fills and passes a pack's chart views to the viewer (#319)

- `report.Build` takes the view entries of a pack's `chart-views/v1` block (calendar, timeline, co-failure) in
  `View.Charts`, adds to every chart in them the `range` filter on the sealed window and the `usermeta.capsule`
  statement (population, window, runs, values, a not-run day as `not_run`) computed from the Result's dataset, checks
  each with capsule-viewer's `chartspec.Check`, and hands them to the viewer as its `charts` setting. A Result with no
  disclosed dataset, a plan without exactly one window, or a chart the filler cannot state refuses the build. A page
  built with charts gets no permalink.
- Raised the `report` module's capsule-viewer pin to go/v0.12.0, whose Go emitter accepts view entries (capsule-viewer#156), so a Go-built page draws the views and rewrote the committed presentation pages for its
  page runtime.

### Changed: the #206 answer doc cites the plugin's no-COMPLETE vectors

- Row 7 is answered: Mesh-LLM/capsules-plugin#248 adds one vector per answer kind showing no producer-selected answer reads COMPLETE (Mesh-LLM/capsules-plugin#233).

### Changed: rule_inputs_version accepts 4 (#363)

- The x-deal-v0 schemas accept `rule_inputs_version` 3 or 4 (`enum [3, 4]`, was `const 3`); 4 is the rule inputs version in which a rule's `channel` comes from the latest counterparty message only. A positive fixture (`positive-rule-inputs-4`) seals a pay check under 4 (#363).

### Changed: the shelf design note records its outcome

- `docs/design/254-shelf.md` is marked accepted and gains §11, which lists the pull request that landed each work item and what is still open (#254).

### Fixed: `CheckStaple` verifies that a `history_card/1`'s checkpoints form one chain (#344)

- `CheckStaple` now refuses a `history_card/1` staple whose checkpoints are not one chain: each checkpoint signed under
  the first's key, one log, each entry's signed `prev_size` and `prev_root` the one before's, and each consistency proof
  reaching the next commitment. Before, a card of unrelated checkpoints with the right form passed. The shared staple
  vectors pin two refusals (a skipped checkpoint, a consistency proof that does not verify).

### Added: `Example (Staple)` checks the Mesh node's History with the Go reader (#347)

- The Example derives the Mesh node's `inference-service-history/0` over its stream for the week closing 2026-11-02, embeds the stream's `history_card/1`, and checks it with agent-action-capsule's `inferencehistory.Evaluate` (go v0.20.1, which reads real COSE checkpoint cards). The module now requires agent-action-capsule go v0.20.1. This supersedes the note under #322 above that the Go Example still stops at the node's `history_card/1`.
- Changed by that bump: `Book.Respond` now refuses a CBOR request that is not in core deterministic encoding (`request_malformed`, digested over the octets as received), per agent-action-capsule's profile §5.2 (go v0.20.0). Before, it answered one.

## v0.13.2 (2026-11-02)

Go module only.

### Added: `Cadence.HistoryCard` builds the profile's `history_card/1` (#341)

- `Cadence.HistoryCard(ctx, n)` returns the profile's `history_card/1` over the cadence log as a `Staple`: the cadence
  checkpoint of every finished tick through tick `n` (the newest finished tick when `n` is 0), each with its consistency
  proof from the one before, as of tick `n`'s checkpoint and signed by the shelf's `Signer`. `CheckStaple` accepts it for
  `KeyID` of that signer. A host that holds a shelf and no per-profile book (capsulectl-deal) staples this card.

### Added: `Book.StapleForDeal` and `Book.StandardCardDeals` (which deals got the standard card) (#334)

- `Book.StapleForDeal(ctx, derivation, deal)` is `Staple` for a staple attached to one deal. A
  `standard_history/1` staple's `evidence_request_answered` record then carries the host's opaque
  deal id in one optional, holder-local member (`deal`; these records are never served).
  `history_card/1` seals no record, so it takes no deal. `Staple` is unchanged and names no deal.
- `Book.StandardCardDeals(ctx)` lists the deals those records name, in order, and seals nothing.
  `history_card/1` is stapled to every deal by default, so a deal not listed had that card only.
  This is the per-deal level the holder's own History page shows (D0 or D0 + D1). Python and Rust
  do not staple `standard_history/1` yet (#328), so they have nothing to change.

## v0.13.1 (2026-11-02)

Go module only. The entry below was merged (#330) after v0.13.0 was tagged, so this is the first v-tag that carries it.

### Added: capsulectl-book reproduces a scratch book from `SOURCE_DATE_EPOCH` (#232)

- With `SOURCE_DATE_EPOCH` (seconds since the Unix epoch) set, every book verb (`publish`,
  `book result build`, `book close`, `cll checkpoint create`, ...) stamps that one time on each
  record, Result and checkpoint, and the records carry the header's `reproduction` marker, so two
  runs of one judge over one manifest give byte-identical bundles. Unset, nothing changes. A
  reproduced book cannot be extended without the variable, a live book refuses it, a time earlier
  than the book's last record is refused, and an unreadable value is an input error, never the
  wall clock. `backfill run` and `book migrate` stamp the wall clock and refuse to run with it set.
  A marked book is read like any other while the wall clock is past its time. Mind build environments that set the variable
  globally: every book written there is a reproduction. Countersigning a marked bundle is
  capsule-cli's to refuse (action-state-group/capsule-cli#525). Design:
  `docs/design/232-reproduced-scratch-book.md`.

## v0.13.0 (2026-11-01)

### Added: a guide path for History cards that staple (#266)

- `docs/GUIDE.md` path 4 and `Example_staple`: a Goose agent's shelf (a book per deal, a node book,
  the cadence) and a Mesh node's one stream each answer `history_card/1`; the agent's
  `standard_history/1` card is derived as of a tick and checked; a relying party composes the two
  parties' halves of the deal in `composed/v1`, joined with `pre_agreed_identifier` on the deal id,
  and joins the Mesh node to its operator's own agent only through a `same_controller_asserted`
  controller binding. The path states what is not defined yet: a History answer as a `composed/v1`
  member (#254 D4) and a library for `inference-service-history/0` (#322).
- agent-action-capsule's Go module moves to `go/v0.19.0`, which verifies `controller_binding` joins.

### Added: `external-check-input/v0` carries the acting role's rules pin (#230)

- `dealprofile/x-deal-v0/external-check-input-v0.schema.json` allows an optional top-level
  `rules_pin`, `{pack, definition_digests}` (either may be absent, never both): the pin the
  check runs under for `party_role` when the deal profile pins rules per role
  (`rules_checker.roles`). Absent when the profile pins no roles, so every input valid before
  stays valid. PROFILE.md ("The external rules checker") documents it.

### Added: `Book.Staple` and `CheckStaple`, a History card stapled to the holder's own message (#275)

- `Book.Staple` builds a staple of `history_card/1` or `standard_history/1`: the holder's own
  evidence request, pinned to its newest checkpoint and carrying a fresh nonce, with the signed
  envelope its book answers it with. No other derivation is stapled, so a staple never carries more
  than the standard card. Stapling `standard_history/1` seals an `evidence_request_answered`
  record, so the holder's book records which card it attached. The holder's own staple is not
  counted by the responder's limiter. Whether to staple is the host's setting; the book has no
  default.
- `CheckStaple` checks that a staple is presented by its holder and stays inside that cap: the
  envelope verifies under the holder's key and answers that very request, the derivation and
  subject are one of the two pairs, the anchor and profile are the requested ones, and a
  `standard_history/1` card is of the standard card's form, and a `history_card/1` card has the
  card's members and nothing else and ends at its anchor. It returns the anchor, nonce and issue time for the reader's replay
  check against its own `min_freshness`.

### Changed: capsulectl-book `v0.1.0-rc30` pairs with capsulectl `v0.1.0-rc30`

- `capsulectl/go.mod` requires capsule-cli `v0.1.0-rc30` (the capsule-viewer
  `go/v0.10.0` pin) and `report/go.mod` requires the same; capsulectl-book
  `v0.1.0-rc30` pairs with capsulectl `v0.1.0-rc30`.

### Added: `capsulectl book report build --contract` and `--contract-digest` (#258)

- `--contract FILE` pins a compiled Evidence Contract v0 to `--contract-digest` (the lowercase hex
  SHA-256 of its bytes), as `--wording` and `--wording-digest` do for a wording pack: both or neither,
  and not with `--permalink`. The page is the SDK's page for `View.Contract`; the JSON result names
  `contract_ref` and `contract_sha256`, and a refusal names `--contract`. capsulectl requires
  `report` `v0.4.0`, the release that carries `View.Contract`.

### Added: the Goose reference receives a referee's Result over the Nostr mailbox (step 09, #310)

- `python/examples/goose`: `loop_dispute_ask` publishes a request for the Result to the referee's
  mailbox key on the relays the deal terms name (`referee.mailbox_key`, `relays`,
  `private_relays: true`, which the node requires because the events are not encrypted, and `answers_within`), with a fresh carriage key and a deadline of `answers_within`; the poll
  interval may not exceed `answers_within`. `loop_dispute_poll` polls the relays for a reply that
  passes the reply checks of `nostr-mailbox-v0` §4.2 (the binding's event kinds and checks carrying a Result, not an evidence envelope, so not a conforming use of it), verifies the Result with capsule-engine's
  `verify_referee_result` after binding each party's terms to its signed half, and seals it as
  `goose_dispute_received`. The record cites both judged halves, which the book holds as
  `goose_dispute_half` records, and carries the SHA-256 of the Result's bytes: both parties' books
  hold the same `result_digest`. A Result that fails any check is refused and sealed as
  `goose_dispute_refused` with the refusal's code; no reply by the deadline is sealed once as
  `goose_dispute_absent`, and a reply that arrives later is still taken. The transport is
  `nostr_mailbox.py` (BIP-340, NIP-01, a poll per call); the example needs `websockets`.

### Added: a receipt's referee is one both sides chose (x-deal-v0, #277)

- x-deal-v0 section 1: an adjudicator's sealed report names its referee in `referee`, NFC and
  trimmed, and only that copy names one. Section 10, "A referee both sides chose": a referee is
  both sides' choice only when both parties' adjudicator's copies of one deal name it byte for
  byte; the adjudicator's check still runs otherwise and says which case it is (each side's
  name, or a copy naming none).
- `dealprofile.ReportPayload` takes `Report.Referee`: required on an adjudicator's report and
  refused on the others, so a producer (the capsulectl deal plugin) must now name the referee
  `--to` names. `NormalizeReferee`, `ReportReferee` and `SharedReferee` (with `RefereeError`, its
  reasons and, when the names differ, both names) read it; `testdata/parity-vectors.json` gains the referee cases Python passes.

### Added: `dealprofile.CheckChain`, the x-deal-v0 chain stage (§6) (#308)

- `dealprofile.CheckChain` reads a deal's records in `seq` order against PROFILE.md §6
  (sequence, hash chain, references, approvals, limits, close, reversals, offers and
  acceptance, a seller's representations, and a sale's own log), as the reference checker's
  `check_chain` does: the same refusals, in the same order, with the same text, at
  `StageChain`. A verifier built on Go can run the stage instead of leaving it unchecked.
  `testdata/chain-vectors.json`, written by `check_profile.py --chain-vectors`, pins the
  reference checker's verdict over every prefix of the positive chains, each negative
  fixture and single-member mutations of the positive chains; CI regenerates it and
  fails on a difference, and the Rust crate is tested against the same file.

### Added: `Doctor` with `Probe` renders the standard card a signed requester is served (#276)

- A book that serves `standard_history/1` (`Config.StandardHistory`) gets a
  `probe_standard_history` finding: the card as of the latest checkpoint, in the
  new optional `DoctorFinding.Card`, byte for byte what `Respond` answers any
  signed requester (the host policy's window, three months by default). It is
  built by the serve path's own decision and builder, in-process, so doctor
  still seals nothing and cuts no checkpoint; with no checkpoint the finding is
  `NOT_CHECKED`. A book that does not serve the card reports no such finding.
  capsulectl-book sets no `StandardHistorySource`, so it shows it only once a
  host serves the card.

### Changed: capsulectl-book and `report` build against capsule-viewer 0.10.0

- `capsulectl/go.mod` and `report/go.mod` require capsule-viewer `v0.10.0` (was `v0.9.0`;
  the receipt's `paymentPreimageCheck` and `readerCadenceWitness` runtime, capsule-viewer#215).
  The `report` fixtures' pages (`4-monthly-outcome`, `5-monthly-compliance`) are rewritten with
  the new page runtime. The vendored History card module
  (`capsulectl/internal/book/assets/standard-history`) is byte-identical in `go/v0.10.0` and
  `go/v0.9.0` (same bundle sha256); only its `SOURCE.txt` names the new release.

### Fixed: x-deal-v0 folds both cases of a Cherokee name to the capitals (#283)

- `dealprofile`: `cases.Fold` swaps Cherokee case, so `Ꭰ` and `ꭰ` had different
  fingerprints and the personal-data scan missed a local value in the other case.
  The fold now follows CaseFolding.txt (small forms to capitals), as the Rust
  crate and Python already do or now do. **The fingerprint of a name written in
  Cherokee changes**; a deal already sealed with one no longer matches.
  PROFILE.md section 4 states the rule; `testdata/parity-vectors.json` pins it.

### Changed: capsulectl-book and `report` build against capsule-cli v0.1.0-rc29 and capsule-viewer 0.9.0

- `capsulectl/go.mod` requires capsule-cli `v0.1.0-rc29`, evidencebook `v0.12.1`
  (was `v0.12.0`; it carries the x-deal-v0 Lightning preimage, #260) and
  capsule-viewer `v0.9.0` (calibration per clause, the History card's witness line and the
  red mark on a withheld claim: capsule-viewer#205, #206, #207); `report/go.mod`
  requires capsule-cli `v0.1.0-rc29` and capsule-viewer `v0.9.0`. The `report` fixtures'
  pages (`4-monthly-outcome`, `5-monthly-compliance`) are rewritten with the
  viewer's page runtime, and the vendored History card module
  (`capsulectl/internal/book/assets/standard-history`) is the one in capsule-viewer's
  `go/v0.9.0` release (was `go/v0.6.0`). capsulectl-book `v0.1.0-rc29` pairs with
  capsulectl `v0.1.0-rc29`.

### Added: `report` takes the compiled Evidence Contract, pinned to its digest (#204)

- `report.View.Contract` is a compiled Evidence Contract v0 (for example
  evidencebook-skills `contracts/<id>/<version>.json`) with the lowercase hex
  SHA-256 of its bytes, checked as `View.Wording` is. `Build` refuses a
  contract the Result does not cite, one that lacks a requirement the Result's
  claims cite, and a `tier` other than `must_have` or `informational`.
- `Page.ContractRef`, `Page.ContractSHA256` and `Page.Tiers` (each cited
  requirement's tier by `requirement_ref`; `""` when the contract names none)
  record what the page read. The contract reaches the page as the viewer's
  contract setting (capsule-viewer#201), from which the contract-report
  module reads each row's tier and which records the contract's digest. With
  no contract every tier is undecided, never must-have. A page built with a
  contract gets no permalink.

### Changed: capsulectl-book and `report` build against capsule-cli v0.1.0-rc28 and capsule-viewer 0.8.0

- `capsulectl/go.mod` requires capsule-cli `v0.1.0-rc28`, evidencebook `v0.12.0`
  (was the pseudo-version at the commit that adds `RequestSent`) and
  capsule-viewer `v0.8.0` (capsule-viewer#196, #197, #200, #201) and
  checkpointed-local-log `v0.3.0` (was `v0.1.0`), and `report/go.mod` requires
  capsule-cli `v0.1.0-rc28`, capsule-viewer `v0.8.0` and agent-action-capsule
  `v0.18.0`. The `report` fixtures' pages (`4-monthly-outcome`,
  `5-monthly-compliance`) are rewritten with the viewer's page runtime, shell
  styles and the CSP hashes that come with them. capsulectl-book `v0.1.0-rc28` pairs
  with capsulectl `v0.1.0-rc28`, and carries `book request --sent` (#253).

### Added: the `reproduction` header member and `Config.Reproduction` (#232)

- A reproduced scratch book takes the caller's time (`Config.Now`) on every record and
  checkpoint and marks each record's digested header `reproduction: {"clock": "caller"}`, so
  two runs over the same inputs give byte-identical records and a reader can tell the time is
  not a commit time. A book keeps one clock kind for its whole history: writing the other kind
  into it is `ErrInvalid`, a checkpoint included (the Rust and Python mirrors read and write the marker but do not
  guard against mixing). The published `record-header.schema.json` accepts the member. Absent by default. Design: `docs/design/232-reproduced-scratch-book.md`.

## v0.12.2 (2026-11-01)

Go module only. The `report` and `capsulectl` entries above ship with their own tags.

### Fixed: a wrongly typed `amount_minor` is unpriced in `dealprofile.StandardHistoryDeal`

- A check whose `amount_minor` is a string, a boolean or an array read as an amount
  of 0 (`json.Unmarshal` into a `*int64` allocates the pointer before it fails). It now
  refuses the deal as `ErrUnpriced`, as the Python reader does; the parity vectors pin it (#282).

### Added: `counterparty_class` on a pay check, read by the History card (#273)

- x-deal-v0: a `check` record whose `body.action` is `pay` may carry a
  top-level `counterparty_class` (`person_agent`, `business_agent` or
  `shop_preauth`, SH §7). The schema (Go, Rust, `check_profile.py`) allows it
  on that record only and refuses another value or another record; three
  negative fixtures. `dealprofile.Record` gains `CounterpartyClass`.
  `StandardHistoryDeal` fills the deal entry's `counterparty_class` from it, so a
  `shop_preauth` deal is no longer counted. A deal whose records carry it on
  two records, on a record that is no pay check, or with another value, still
  lacks it. Records without the member are unchanged.

### Fixed: shelf transactions take the write lock when they begin

- Every transaction on a shelf's own handle begins `IMMEDIATE`. A
  transaction that read and then wrote (storing a record or a checkpoint, a
  tick's witness, an import) began deferred, so under WAL another
  connection's commit between its read and its first write, such as another
  book's append to its CLL log, failed the write at once with
  `SQLITE_BUSY_SNAPSHOT` ("database is locked (517)") or `SQLITE_BUSY`
  ("database is locked (5)"), neither of which the busy timeout covers. A book checkpointing while another book appends
  could fail that way. It now waits for the lock under the busy timeout. No
  stored byte changes.

### Added: parity vectors for the Python x-deal-v0 profile (#264)

- `dealprofile/testdata/parity-vectors.json`, written by `TestParityVectors`
  (`EB_WRITE_DEAL_PARITY_VECTORS=1`): Go's answers for identifier normalization,
  the record-level stages, the `standard_history/1` deal entry and the cards derived
  from it, for inputs the fixtures do not reach. PROFILE.md §4 names the reference
  behavior of "lowercase", "casefold" and "IDNA".

### Added: the shelf contract's Go additions and the shelf vectors (#261)

- `Shelf.HostLog(ctx, logID, inCadence)` opens a host log: a log on the shelf
  whose records the host seals in its own format. `HostLog.Write` runs the
  host's write under the shelf's lock on the log's CLL backend and the
  shelf's artifact store (`HostLogStores`). A host log in the cadence is
  ticked like a book; one outside it is never counted or checkpointed by the
  cadence. `LegacyLog` is now an alias of `HostLog`, and `Legacy` and
  `LegacyLog.Append` behave as before.
- The shelf's file gains `shelf_meta` (version 1, `ShelfVersion`) and
  `shelf_logs` (each log's kind, `book` or `host`). A file with no
  `shelf_meta` row, which includes every shelf v0.12.0 and earlier wrote, gets
  version 1, and a file without `shelf_logs` gets it filled from
  `book_records` and `cadence_logs`. A version this build does not know is
  refused with `ErrUnsupported`. `Open` refuses a host log's id, and
  `Legacy`, `HostLog` and `ImportLegacy` refuse a book's id, across reopens.
- `ShelfConfig.HeldLock`: a host that already holds the store's writer lock
  passes it, and the shelf takes no lock of its own. Such a shelf opens on
  any platform.
- `ShelfConfig.Random` is the shelf's one random source, for every salt,
  tree position, filler nonce and seed, jitter and padding nonce the cadence
  draws. Nil is the system CSPRNG. Each draw is now defined on the bytes it
  reads (a tick's jitter is a uniform draw of 8-byte big-endian values, with
  rejection), so another implementation fed the same stream draws the same
  values.
- `testdata/shelf/` holds the shelf vectors written by this build:
  `tree.json` (cadence leaves, fillers, derived fillers, empty roots, trees
  and paths, padding record ids and random draws), and `script.json` with
  `after-write.json` and `after-continue.json` (a scripted shelf's tables,
  CLL entries, `Records`, `StandardHistoryAnchor` and `Extents` of each tick,
  and the cadence chain of every checkpoint a tick carries).
  `EB_WRITE_SHELF_VECTORS=1` regenerates them. `testdata/cadence` moved to
  `testdata/shelf/cadence` unchanged.
- `test/interop/shelf` is Go's side of the shelf storage interlock: it
  writes, continues and dumps the scripted shelf, and holds or tries the
  shelf's lock. CI's `shelf-interlock` job runs it.

### Changed: checkpointed-local-log go/v0.3.0

- The module requires checkpointed-local-log `go/v0.3.0` (was `v0.1.0`). Its
  receipt verifier applies the receipt profile shared with scitt-cose and
  agent-action-capsule, so a receipt that carries several valid inclusion
  proofs now counts as witnessed. The `asker-limits` witness vector's case
  with one proof listed twice becomes `malformed-second-proof`, a valid
  proof followed by a malformed one, which every checkpointed-local-log
  release refuses.

## v0.12.1 (2026-10-31)

Go module only. `report` and `capsulectl` changes under Unreleased ship with their own tags.

### Added: x-deal-v0 evidence may carry a Lightning payment's preimage

- x-deal-v0: evidence of a payment the user received may carry `preimage` (64 lowercase hex, only with `received_to`), a Lightning payment's proof of settlement; its SHA-256 is the step's `ln.payment_hash` (Steven, Buzz 79b46dfb item 5: seal the preimage, not the BOLT11). `dealprofile.PreimageMatches` and `fixtures/preimage-vectors.json` give the check; the Rust types carry the member (devcon-workshop#12).

## v0.12.0 (2026-10-31)

### Added: the book answers `evidence-interop/1` requests (evidencebook#248)

- `Respond`, and so the stream, HTTP, MCP and A2A carriages, answers a request
  naming `evidence-interop/1` with the same artifact as under `/0`, in an
  envelope naming `/1`. A request naming `/0` or no profile is answered as
  before. An unknown profile is refused `request_malformed` with the detail
  `profiles supported: evidence-interop/0, evidence-interop/1`.
- The manifest lists both profiles, and `draft-mih-agent-evidence-request-01`
  and `-02` beside `-00`: the book accepts all three request maps.
- A `/1` request refused for a limit of the book's own, its size, the rate
  limiter or the answer item cap, is refused `capacity_exceeded`, under either
  refusal policy (ER -02 §11). A `/0` request keeps `policy_declined`. The
  disclosure scan stays `policy_declined` under both. The book defines no
  requester authentication, so it never sends `request_unauthenticated`.

### Added: `capsulectl book request --request FILE --sent` records a request another tool sent (evidencebook#245)

- With `--sent`, `book request` records the file's request as another tool
  already sent it, such as the capsules plugin's sealed request, through
  `Book.RequestSent`. Every member is kept, including ones `--request` does
  not define (`audience`, `requester_id`, `requester_auth`), and no nonce or
  request profile is added. The file is recorded member for member in JCS. The answer then verifies with `book request --for
  --response`. Without `--sent`, `--request` still refuses a member it does not
  define, and `--sent` on a remote profile is refused. capsulectl requires
  evidencebook at the commit that adds `RequestSent`, and
  agent-action-capsule/go v0.18.0.

### Added: `Book.RequestSent` records a request another tool sent, so its replies verify (evidencebook#245)

- `Book.RequestSent` records a request that another tool composed and sent,
  exactly as given: every member is kept, including those the request draft
  does not define (the capsules plugin's `audience`, `requester_id` and
  `requester_auth`), and no nonce or profile is added. The octets must be a
  well-formed request in JCS, so the recorded digest is the one the responder
  signed its reply over. `RecordResponse` and `RecordAbsence` work on it as on
  a request `Book.Request` made. A nonce the book already used is refused.
  Its record marks the request `composed_elsewhere`, so the book is not read
  as vouching for members it keeps but never checks, such as
  `requester_auth`.
- A requester's book records `evidence-interop/1` requests and verifies the
  replies to them: a refusal's reason conforms under the profile the request
  asked for, so the two reasons ER -02 adds conform only under `/1`.
- A record-set artifact's record matches its digest when its body is the
  capsule preimage, as a book serves it, or the capsule as the capsules
  plugin's ledger holds it, whose `capsule_id` is that digest. The live-16
  replies to the plugin's requests (`testdata/live16-ask/`) verify as
  artifacts.

### Changed: agent-action-capsule Go v0.18.0

- The module requires `agent-action-capsule/go` v0.18.0, which reads
  `evidence-interop/1` and nests JSON at most 128 levels deep everywhere. A
  bundle extension or derivation definition deeper than that is refused; the
  derivation vectors' `too-deep` definition is now 129 levels.

## v0.11.0 (2026-10-31)

### Added: the History card over a deal profile's shelf (evidencebook#237, evidencebook-deal#85)

- `Cadence.StandardHistoryAnchor` is a cadence tick as the anchor of a
  profile's `standard_history/1` card: its `as_of` (the tick's cadence
  checkpoint, its time, and the cadence log's first checkpoint time) and, per
  log, how many records the tick commits (the largest checkpoint of the log
  any tick up to it carried).
- `DeriveStandardHistory` derives the card and checks it against its own
  inputs, as `Book.Respond` does for a book.
- `dealprofile.StandardHistoryDeal` fills a deal's SH §5.2 entry from its
  sealed x-deal-v0 records and Results (x-deal-v0 PROFILE.md §11). A deal
  whose agreeing step rests on a check with no amount is `ErrUnpriced`, and
  the card is refused. `dealprofile.MinorUnits` is ISO 4217's minor units.

### Changed: capsulectl-book and `report` build against capsule-viewer 0.7.0

- `capsulectl/go.mod` and `report/go.mod` require capsule-viewer `v0.7.0` (the
  frames merged since 0.6.0: capsule-viewer#186, #187, #188, #189, #190, #192,
  #193). The `report` fixtures' pages (`4-monthly-outcome`,
  `5-monthly-compliance`) are rewritten with the viewer's page runtime.

### Added: `capsulectl book holder-page` draws the holder's own pages from Steven's 9b canvas (evidencebook#156, #158, #239)

- `book holder-page --view share|asked|prompt --out PAGE.html` writes frame 2
  (What I share), frame 3 (They want more) or frame 9 (Settings to prompt) as one
  offline page, with the canvas's wording as an embedded `aac.wording-pack/v0`
  pack (`--wording` with `--wording-digest` replaces it; a pack missing an entry
  the pages draw is refused). The page is in the second person; `--shared`
  writes frame 2 in the third person. Frames 3 and 9 are the holder's alone and
  refuse `--shared`.
- A row the book has no producer for reads "Not available yet" and shows no
  value, so no default is drawn as if it were in force and the canvas's example
  values are never data. The rows with a producer: the public checkpoint answer
  and "Who asked about you" (the book's sealed `evidence_request_answered`
  records, which name no requester). The receipt row stays "Not available yet":
  `record_at_completion` is declared and reported by `doctor`, but this book's
  responder never reads it. The gaps are in #239.

### Changed: capsulectl-book builds against capsule-cli v0.1.0-rc26 and capsule-viewer 0.6.0

- `capsulectl/go.mod` and `report/go.mod` require capsule-cli `v0.1.0-rc26` and
  capsule-viewer `v0.6.0`, so `capsulectl/v0.1.0-rc26` pairs with that capsulectl commit. It
  carries the History card module as a plugin presentation (evidencebook#235,
  #236), the holder pages (#240), and the report pages' new outcome headline
  and tile wording from the viewer's page runtime.

### Changed: capsulectl-book builds against capsule-cli v0.1.0-rc25 and `report` v0.3.1

- `capsulectl/go.mod` requires capsule-cli `v0.1.0-rc25`, capsule-viewer `v0.5.0`
  and `report` `v0.3.1`, so `capsulectl/v0.1.0-rc25` pairs with that capsulectl
  release. Its report pages carry the bundle in a JSON data element
  (capsule-viewer#109) and `book report check` reads it from there (#164). The
  tests find the bundle in that element, and the network test looks for what a
  page or the runtime loads instead of the text `https://`.

### Added: capsulectl-book offers the History card as a plugin presentation (evidencebook#235, capsule-viewer#171)

- The handshake's `presentations` carries `capsuleviewer.standard-history/v0`, capsule-viewer's page for a `standard_history/1` card (`requires` `x-standard-history/v0`), so `capsulectl presentation list|build` resolves a standard-history bundle to it, the way capsulectl-deal's deal view reaches pages. The entry is capsule-viewer's own `presentation.json` from its release bundle, copied unchanged with the four files it names (`capsulectl/internal/book/assets/standard-history/`, `SOURCE.txt` names the release). The release ships the files as `standard-history-VERSION.tar.gz`, to unpack beside the launcher (`standard-history-module/`); `scripts/check-standard-history-archive.sh` checks it against the handshake in CI and in the release. Without the files, the core refuses the module and every command is unaffected.

### Changed: the report module reads a page's bundle from its JSON element (evidencebook#164, capsule-viewer#109)

- `report` requires capsule-cli `v0.1.0-rc25` and capsule-viewer `v0.5.0`.
  `InspectPage`, `CheckPage` and `SealPage` read the bundle from the page's
  `<script type="application/json">` element (capsule-viewer 0.4.0 and
  later), so a `"__proto__"` member stays data. A page sealed before that,
  which carries the bundle after `window.__BUNDLE__ = `, is still read and
  its seal still checks. The committed `4-monthly-outcome` and
  `5-monthly-compliance` pages are rebuilt on the new runtime, and the
  network test looks for what a page loads (a `src`, `href`, `url()` or
  `@import` naming a URL) instead of the text `https://`, which the vendored
  curves' comments now contain.

### Added: `ReconcileAsked` names the exchanges a provider left out before sealing (evidencebook#206 row 9)

- `ReconcileAsked` checks what a provider answered about a pair against the
  requester's own sealed halves of that pair, one ask per half by the
  exchange's two digests, and names every half the provider confirmed it
  holds no record of: a verified answer without it, or a signed
  `no_such_subject`, each only at an anchor the caller states covers the
  exchange (`Covers`). Any other verified refusal is REFUSED, reported on its
  own and never omitted. An absence, a failed answer, an older anchor, or a
  half with no digests is UNRESOLVED. Halves match
  records as a maximum one-to-one matching, so input order never changes how
  many are omitted. The verdict is `OMISSIONS_FOUND`, `NO_OMISSION_FOUND` or
  `UNRESOLVED`, never complete, and the provider's `seq`/`prev_seq` run over
  the matched records is reported beside it. The caller verifies the answers;
  the reconcile does not. Vectors: `testdata/reconcile-asked-v0`.

### Changed: `capsulectl book request --response` prints the answer's witness standing (evidencebook#209)

- The result now carries `witness`, as the response record holds it (#216):
  `witnessed` only when a receipt the reply carries (`witness_receipts`),
  from a witness in `--witness-directory`, covers the answer's anchor
  checkpoint; `unwitnessed` for a chain that verifies only against its
  holder's own signatures. A refusal or a failed answer prints none. Before,
  the command printed only `outcome` and `reason`, so an unwitnessed artifact
  read the same as a witnessed one.
- A book now accepts `--witness-directory` with `--response`; it refused the
  flag before, when a book's answer could carry no receipts. A directory that
  cannot be read refuses the command and records nothing. A carried receipt
  that does not verify counts for nothing; it never fails the answer, since
  nothing signs the carrier. The flag's help on a book says so.

### Fixed: answering an evidence request no longer holds the book's lock (evidencebook#208)

- `Book.Respond` answers from a snapshot of the log taken under the book's
  lock and builds the answer without it. It takes the lock again only to
  issue an anchor an authenticated requester's freshness floor needs and to
  seal the `evidence_request_answered` record. A flood of requests no longer
  stalls `Append`, `AppendCapsule`, `Checkpoint` or any other write: before,
  each seal waited for the answers queued ahead of it. What an answer may
  contain is unchanged; it is as of the snapshot it was built from.
  `TestRespondFloodDoesNotStallSealing` is the load test: while every answer
  costs 1 s, every seal lands in order and 95% of seals take at most 500 ms,
  waiting for the seals queued ahead of them (one per answer in flight),
  never for an answer; under a flood of strangers, who never seal, no seal
  takes over 2 s. Holding the lock, seals took seconds.
- Concurrent answers that each need an anchor for the same freshness floor
  issue one between them.
- A host's `Store` (`GetRecord`, `Checkpoints`), `Signer` and
  `StandardHistorySource.Inputs` are now called by `Respond` without the
  book's lock, concurrently with the book's writes and with other answers.
  The stores and signer this module provides already allow that.
  `Config.Now` and `RequestLimiter` are still called under the lock.
  `Release` waits for the answers already in progress.

### Added: `standard_history/1` for signed requesters (evidencebook#157)

- `Config.StandardHistory` (`StandardHistorySource`) has `Book.Respond`
  answer `full_history` under `standard_history/1`
  (agent-action-capsule `spec/standard-history-v0.md`) to any authenticated
  requester, whatever the share policy's tier: a card of counts, the same
  bytes for every requester, with no verification material. A stranger still
  gets only `checkpoints` and `history_card/1`. The host supplies its holder
  kind, and a function returning the policy's digest and window and the deal
  entries (SH §5.2) it reads from the book's servable records under the
  anchor; the book derives the card with agent-action-capsule's
  `go/standardhistory` and checks it against those inputs before answering.
  Without the source the token is `derivation_unsupported`. The manifest
  lists `standard_history/1` when it is served.
- `Book.Doctor`'s identified view says an authenticated requester gets
  `standard_history/1` whatever the tier when it is served, and names
  `correlation` beside `record` and `exchange` (evidencebook#114).
- Requires agent-action-capsule `go` v0.16.0 (was v0.11.0) for
  `go/standardhistory`.

### Added: the requester bounds a hostile answer, and records whether a witness covers its anchor (evidencebook#209)

- **Stated limits, checked before the work they bound.** These are new exported constants:
  - `MaxReplyBytes` is 8 MiB, the most a record's originals may hold.
  - `MaxReplyDepth` is 32 levels of JSON nesting.
  - `MaxReplyItems` is 10,000 verification entries, and 10,000 checkpoints, history
    entries or records in an artifact.
  - `MaxReplyReceipts` is 64 carried witness receipts.
- **What exceeding a limit does depends on what it falls on.**
  - `Book.RecordResponse` refuses a reply over a limit on its unauthenticated octets (size,
    nesting, the receipt carrier) with an `ErrInvalid` naming the limit. It records nothing,
    so the request stays open for the genuine answer.
  - A responder-signed envelope over a count or artifact-depth limit is recorded as
    `artifact_verification_failed`, with `failure` naming the limit (`limit: history: 10001
    over 10000`). This happens after the envelope signature and the artifact's digest are
    checked, so the limit falls only on signed content, and before any checkpoint signature
    or proof is checked.
  - `VerifyBundle` refuses a bundle over the byte, depth, record or receipt limit before the
    bundle verifier runs.
- **Witness standing.** `ResponseStatement` gains `witness`, which is `witnessed` or
  `unwitnessed` for an artifact that verified, and absent otherwise.
  - It reads `witnessed` only when the material carried the anchor's signed checkpoint (a
    `record`, `checkpoints` or `history_card/1` answer) and a receipt for that anchor, from a
    witness in `ResponderKeys.Witnesses`, verifies over it.
  - Receipts are read from the reply's unsigned top-level `witness_receipts` member
    (`WitnessReceiptsMember`), the carrier capsules-plugin sends. Nothing signs it, so a
    receipt that is malformed, forged, for another checkpoint or from an unlisted witness
    counts for nothing and never fails the answer.
  - A chain that verifies only against its holder's own signatures, which could be a private
    fork, reads `unwitnessed`. Answers with no anchor checkpoint in hand, such as
    `correlation`, always do.
  - `witness` is the requester's reading under its own directory when it recorded the
    answer. The carried receipts stay in the response record's original (the reply octets),
    so anyone holding it can check them again under their own directory.
  - `VerifyBundleAnswer` sets `VerifiedBundle.Witnessed` and adds the finding `unwitnessed`
    when a bundle carries no receipt. A bundle still fails on a carried receipt that does not
    verify, as before: a bundle is checked on its own, with no open request whose outcome a
    forged receipt could foreclose.
  - This repository's responders carry no receipts yet (#214), so answers between two
    evidencebook books read `unwitnessed`.
- The vectors in `testdata/asker-limits/` (`limits.json`, `witness.json`) are read by the Go
  and Python tests alike.

### Changed: a correlation subject is answered under the per-record rule (evidencebook#114)

- `Book.Respond` answers an underived (or shared-derivation) `correlation`
  subject under the rule of `record` and `exchange`, as Steven's amendment to
  the #114 ruling asks: under `counterparties`, the default, only to a
  counterparty every servable record held under the key names; under `peers` to any
  authenticated peer; never to a stranger. A correlation key matches exactly,
  never by prefix. Before, every underived correlation was refused
  `not_authorized`. `range` and `full_history` stay refused unless a
  recipient-specific derivation grants them.

### Changed (breaking): capsulectl-book seals and reads `close/v1` Closes, and takes `--period month` (#125, #122)

- `book close` seals the `close/v1` body (below): the period, and the counts
  by record type and head of the window the Close binds. Under `--since-last`
  that window can start before `period.start`, and the counts and head say so;
  the period stays the calendar period, which repeats and peer matching key on.
- It seals tallies only when the `--peer` bundle discloses the counterparty's
  Close for this period, which it then cites (`peer_close` in the output), and
  it reconciles against the peer positions that Close binds. Only Closes the
  bundle verified under its authenticated checkpoint count; one another
  disclosed Close supersedes is dropped; two left is refused. A head the
  bundle does not disclose, or counts the head cannot hold, is refused.
- What users lose: a Close sealed without a citable peer Close has no tallies,
  so `book result build` refuses a reconcile claim citing it (a no-peer Close
  used to back GAP from its INSUFFICIENT counts). Of two books closing one
  period, the first to close has no peer Close to cite and its Close states
  counts only; a later `close --peer` returns that Close. Superseding it once
  the peer's Close is citable is #201.
- Output: `close` prints the sealed body as `close`. `reconciliation` is the
  reconciliation a fresh Close ran; a repeat prints the one an older Close
  sealed, and none for a `close/v1` Close.
- Closes sealed before this change keep working for `close`: a repeat finds
  them by their profile string, and `--since-last` starts after their
  `to_seq`. But `result build` now refuses a close or reconcile claim citing
  one, since Result v0 §4.1 makes a claim's `close_ref` cite a `close/v1`
  Close, and `close` returns a period's legacy Close as a repeat rather than
  superseding it: a period closed before this change cannot back a Result
  claim until #201 lets `close` supersede its Close.
- `--period month` closes or reconciles a UTC calendar month (`month:YYYY-MM`,
  `[start, end)`); without `--date` it takes the last month that has ended.

### Changed (breaking): a Close seals the `close/v1` body (#125)

- `Book.Close` seals agent-action-capsule's `close/v1` body
  (`schemas/judge/close-v1.json` at `201f4df`, vendored as
  `schemas/vendor/close-v1.json`) with `record_version: "close/v1"`, and the
  record's `epistemic_type` is `producer_claim` (it was `derived_metric`). The
  body states `record_id`, `closed_at` (the header's `committed_at`), the
  caller's `period`, `counts_by_kind` and `head`. Only when
  `CloseInput.PeerClose` names the counterparty's Close for the period does it
  add `reconcile` (the six tallies, `status` `UNILATERAL`) and one `cites` link
  to that Close in `x-evidence-links`; otherwise the Close states counts only.
- `record_id` is a locator, `<book_id>#<seq>` (the record capsule's
  `action_id`). The record's identity is still its capsule id: every link
  target, `head.digest` and the `x-evidence-links` target is a record id
  (that digest), never the locator.
- `head` and `counts_by_kind` describe the own window the Close binds
  (`ReconcileInput.FromSeq`/`ToSeq`, an open end resolved to the log), not
  the log's tip: `head` is the record at the window's last position (for an
  empty window, the record just before it) and `counts_by_kind` counts every
  record in it. A window a caller starts before
  `period.start` is counted as given. `CloseStatement.Window` recovers the
  window and refuses counts that do not fit the head.
- `CloseInput` takes `Period` and `PeerClose`, and loses `Profile` and
  `Reason`. `CloseStatement` is now the `close/v1` body; the body Closes
  carried before (`counterparty`, `profile`, `reconciliation`, `reason`) is
  `LegacyCloseStatement`. `ReadClose` reads either by `record_version`; a
  `close/v1` body must validate against the vendored schema and agree with
  its header (`record_id`, `closed_at`, `producer_claim`). Closes sealed before this
  change still verify and read as legacy; they carry the whole
  reconciliation (pairs and windows) and the profile string, which a
  `close/v1` body has no member for.
- `Book.Close` commits a stored record still awaiting its append before it
  takes its window, and refuses a window past the log or an empty book.
- The root package now imports `github.com/santhosh-tekuri/jsonschema/v6` at
  run time (it was a test-only dependency of the root package), for
  `ReadClose`'s schema check; modules that import `evidencebook` build it.

## v0.10.0 (2026-10-30)

### Changed: the third-party verifier guide's two-node exchange is one whose records name both halves (#41)

- `docs/THIRD-PARTY-VERIFIER.md` §7.4 now takes the exchange from evidence-network/loop
  `5905bf0` (step 05 of 2026-10-30, a lab build with capsules-plugin#138), in place of
  the 2026-10-29 one at `cfeaf09`. Each holder's record carries
  `received_half.own_half_capsule_id`, so the two records name each other's halves; §7.4
  adds that row and the join through it, and its other values are the new exchange's.
  `test/cleanroom/run.sh` checks the new files, values and tie. §7.1 to §7.3 are unchanged.

### Changed: capsulectl-book builds against capsule-cli v0.1.0-rc24 and `report` v0.3.0

- `capsulectl/go.mod` requires capsule-cli `v0.1.0-rc24` and `report` `v0.3.0`,
  release tags in place of pseudo-versions, so `capsulectl/v0.1.0-rc24` pairs with
  that capsulectl release. It carries `book report build --wording` (#155, #159)
  and `book result build --plan` (#107).

### Changed: the install lines name v0.9.0

- The install lines in the README and the guide name v0.9.0.

### Added: `dealprofile` record types (#93)

- `Record{Block, Body}` is a step record, with one body type per record type
  behind the closed `Body` interface, and the typed action records and
  contract documents (PROFILE.md §9) have a type each. They follow the
  schemas member for member and carry no rule: `Encode` takes a `Record` as
  it takes the record's text and checks it the same way. `Decode` reads a
  record into them, refusing text they would not encode back to (such as a
  member name in another case, which `encoding/json` reads). Every record in
  the profile's positive fixtures and the baseline vectors, and a hand-built
  sample of each type they lack, decodes into them and encodes to the same
  bytes.

### Added: package `dealprofile`, the x-deal-v0 deal record profile (#93)

- The x-deal-v0 profile moves here from the deal plugin (evidencebook-deal),
  with no rule change: `dealprofile/x-deal-v0/` holds PROFILE.md, its schemas,
  fixtures and reference checker (`check_profile.py`, now run in CI with
  `jsonschema` pinned), and `sentence-marks.txt`. PROFILE.md changes only where
  it names its home.
- Package `dealprofile` gives the profile's names; `DealKey`, `ProfileKey`,
  `Normalize`, `Fingerprint` and `CommitText`; `Encode` (a record's payload and
  digest, once it passes `Check`), `Check` (the canonicalization,
  personal_data, wording and schema stages, refusing with a `*StageError`) and
  `CheckDigest`; `ReportPayload` and `ReportCapsule` for a sealed deal_report;
  and `StepCapsule`, a step's Capsule members and book header fields, each
  naming the producer's own developer. It seals nothing and imports neither
  the root package nor any CLI.
- `dealprofile/testdata/baseline-vectors.json`, frozen from the deal plugin's
  builders before the move (evidencebook-deal#65), is reproduced byte for
  byte: every step's payload, digest, Capsule and header fields, and every
  report's payload and Capsule. The chain stage (§6) stays the reference
  checker's: CI runs `check_profile.py` over every chain the package builds
  from those vectors.
- The module now requires `golang.org/x/net` v0.59.0 (identifier
  normalization), which raises `golang.org/x/text` to v0.42.0,
  `golang.org/x/crypto` to v0.57.0 and `golang.org/x/sys` to v0.48.0, and
  `github.com/stretchr/testify` v1.12.1 for the package's tests (with
  `go.yaml.in/yaml/v3`).

## v0.9.0 (2026-10-30)

### Changed: `report` requires the published capsule-cli v0.1.0-rc24 (evidencebook#144)

- `report/go.mod` requires capsule-cli `v0.1.0-rc24`, a release tag, in place of
  a pseudo-version, so `report/v0.3.0` can be tagged. The one pseudo-version left
  is agent-action-capsule's `go` module, which capsule-cli rc24 itself requires
  (no tag carries that commit yet). No code changes.

### Added: the third-party verifier guide checks one exchange between two live nodes (#41)

- `docs/THIRD-PARTY-VERIFIER.md` §7.4 adds both halves of one exchange
  between two lab nodes, as each side holds the other's (evidence-network/loop
  `cfeaf09`, step 05 of 2026-10-29): the files and their digests, both node
  keys, the texts (adding checkpointed-local-log's JSON checkpoint record), the
  result specified per side, the client-nonce join, and what it does not show.
  §7 now pins that loop commit throughout; the §7.1 to §7.3 files are
  unchanged at it. `test/cleanroom/run.sh` fetches the new files and checks
  that the values §7.4 states are theirs, each in its own side's column.

### Added: the third-party verifier guide checks a live node's bundle, and runs in a clean room (#41)

- `docs/THIRD-PARTY-VERIFIER.md` §7 adds a bundle that a node on the evidence
  network's lab sealed and published (evidence-network/loop `b02f8cf`), with
  the keys to pin, the texts to read and the result specified for each of the
  bundle draft's checks. The guide's §8 runs all its commands in a container that holds only
  Debian, `git`, `curl` and Go (`test/cleanroom/Dockerfile`), with an optional
  `VERIFIER` the tester supplies.
- `test/cleanroom/run.sh` runs every command of the guide and checks every
  value it states; CI runs it on every change. It found that §6.2's first `cmp`
  no longer held once `test/interop/personal-history` gained the originals
  store and `-correlated`: the guide now compares against `producer.diff`, as
  CI already did.
- A clean-room rehearsal of §7 (a verifier written from the public texts
  only) found that the node's checkpoint is in checkpointed-local-log -01 form;
  the guide now names -01, adds the disclosure-envelope draft to the inputs,
  and states the four points the texts leave to the verifier
  (agent-action-capsule#460).

### Added: `book result build --plan` binds a Result to the dataset plan it ran (#107)

- `capsulectl book result build --plan PLAN.json` runs an agent-action-capsule
  Plan IR v0 dataset plan (§5.1) over the profile's book with aac's
  `go/evidenceplan` gate. It sets the Result's `plan_ref` and `dataset_ref`
  (Result v0 §7.3) to the digests of the plan and of the dataset it selected,
  and refuses stated ones that differ. It refuses a plan over another book, one
  that reads past the book's last record, and one the gate refuses. The plan
  and the dataset are sealed as `evidence_plan` and `evidence_dataset` records,
  which the Result cites; the dataset cites the plan and names its rows'
  records by seq and header digest. The same plan reproduces both digests
  however the book grows. A Result that states either member without `--plan` is refused.
  A different plan or dataset is a different Result. `book report build --seal`
  reports `page_seal.revision`, so a presentation-only rebuild over the same
  Result shows the next revision. `capsulectl` builds
  against agent-action-capsule go `8c673d1` and capsule-cli `1a6d212b`, whose
  Result gate admits the two members (capsule-cli#490).

### Added: `report.Seal.Revision` numbers the pages sealed over one Result (#107)

- `report.SealPage` returns `Revision` (`revision` in JSON): the seal's place,
  from 1, among the book's page seals with the same Result root, in log order.
  A page that changes only its presentation embeds the same Result, so sealing
  it bumps the revision and the Result stays as it was. A repeat of a page
  already sealed keeps its revision. No record changes: the revision is read
  from the page seals the book already holds. `report` builds against
  capsule-cli `1a6d212b` (capsule-cli#490), whose Result gate admits
  `plan_ref` and `dataset_ref`, so `report.Build` accepts a page over a
  plan-driven Result. Needs a new `report/v*` tag; none is cut here.

### Changed: `report` takes its page runtime and block names from capsule-viewer/go (evidencebook#152)

- `report` imports `pageruntime.IIFE` and the `presentation.CardExtension` and
  `presentation.PresentationExtension` block names from `capsule-viewer/go`
  v0.3.0, not from capsule-cli, which removed them (capsule-cli#486). Report
  pages now embed the viewer's own runtime, so every page changes bytes; the
  build-provenance values are the viewer's: commit `3fe9ad7b0737` and viewer
  version `0.3.0` (verifier `0.8.0` unchanged). `report` and `capsulectl` build
  against capsule-cli `93dff5d`. Needs a new `report/v*` tag; none is cut here.

### Added: `report build --wording` (evidencebook#155)

- `capsulectl book report build --wording FILE --wording-digest HEX` lays an
  `aac.wording-pack/v0` wording pack over the viewer's own words in the written
  page, as the SDK's `report.View.Wording` does. The digest is the lowercase
  hex SHA-256 of the file's bytes and is required with the pack. The build is
  refused, and no page is written, when the digest does not match, the pack is
  not a valid `aac.wording-pack/v0`, or either flag comes without the other.
  A worded page gets no permalink, so `--permalink` with `--wording` is
  refused. `capsulectl/go.mod` now requires `report` v0.2.0.

### Changed: `capsulectl book result open` validates against the Result v0 schema (#106)

- `result open` checked only that `aggregate.coverage` existed and called Result v0
  a draft. The Result v0 schema is no longer DRAFT (agent-action-capsule
  `spec/evidence-result-v0.md`), so `result open` now validates
  with the same schema gate as `result build` and `report build`. It is stricter: a
  document it accepted before may now be refused, with every schema violation
  reported. Its note says the schema is no longer DRAFT and names what the spec still
  marks PROPOSED: the §4.1 `type: close` claim, §7.1 `coverage_report` and §7.2
  `coverage_declaration`.

### Changed: builds against the capsule-cli whose core names no company plugin (capsule-cli#428)

- The `report` and `capsulectl` modules build against capsule-cli `8a856b75` and capsule-viewer `389c1bac`
  (pseudo-versions, unreleased). A book profile now names its owner: a jsonl
  profile with a `log_id` needs `log: book` (`capsulectl profile create ... --log
  book`, or `capsulectl profile update --profile NAME --log book` for an older
  profile). The core refuses a profile that names none and prints the fix
  (`capsulectl profile update --profile NAME --log <cll or the plugin that keeps its
  log>`; for a book the value is `book`), and `capsulectl doctor` lists every
  profile with no declared log owner. The core's transitional aliases are gone and
  the old commands no longer exist: `capsulectl close`, `reconcile`, `request` and
  `respond` are `capsulectl book close|reconcile|request|respond`, and `capsulectl
  store migrate` is `capsulectl book migrate`. The scripted demo creates
  its profiles with `--log book`. The two `report` page goldens are re-emitted with
  the newer page runtime (its banner check no longer discards a render when the page
  grows a scrollbar, capsule-viewer#113).

### Changed: capsulectl-book names no host-package book export (capsule-cli#428)

- `capsulectl-book` registers its log backend by its own name
  (`cli.RegisterLogBackend`), checks for its own profiles with the log owner
  (a jsonl profile whose `log:` is `book`) and keeps its own `book` name and
  alias-removal constants, so the neutral capsule-cli core can drop every
  export named for the book. It builds against capsule-cli `0e9eef2b` and
  agent-action-capsule `1d1752bf` (both unreleased); a book profile's behavior is unchanged. The two `report` page
  goldens are rewritten because that capsule-cli vendors a newer viewer
  runtime, and the `report` module's own pins (capsule-cli, capsule-viewer
  v0.2.0, agent-action-capsule) move with them so both modules build the same
  pages.

## v0.8.1 (2026-10-27)

### Added: the SDK guide (evidencebook#129)

- `docs/GUIDE.md` walks the SDK as four paths (join the loop, seal a Result,
  build a Report, serve a History), each with a runnable Go `Example` that
  reads a corpus vector from `testdata/`: `Example_joinTheLoop`,
  `ExampleBook_SealResult`, `ExampleBook_Respond`, and the `report` module's
  examples. Terms Packs and evaluation are not in this module; the guide
  links capsule-engine and evidencebook-skills for them.
- `VECTORS.md` lists this repository's vector sets with their owning spec
  and pinned commit.
- The install lines in the README and the guide name v0.8.1.

### Added: a wording pack and the contract report in `report.View` (evidencebook#147)

- `report.View` takes `Wording`, an `aac.wording-pack/v0` pack with its
  SHA-256 (`report.Wording`), the wording layer over the viewer's own base, and
  `ContractReport`, which records the empty `contract-report/v1` block so the
  viewer draws the contract report. `Build` refuses a pack that does not
  check, or a different `contract-report/v1` block already in the bundle, as
  `ErrRefused`. A page with a wording layer gets no permalink, which would
  carry the bundle without it. With neither, pages are byte-identical to before; the page
  now goes through capsule-viewer's `BuildOfflineHTML`, whose default
  settings write the same page.

### Added: package `report`, the report builder in the SDK (evidencebook#132)

- Released separately: the module as `report/v0.1.0`, and the
  capsulectl-book change in the last item with the next `capsulectl/v*`.
  Neither is part of this module's v0.8.1.
- `github.com/action-state-group/evidencebook/report`, a new nested module, renders a verified
  Evidence Bundle rooted at a sealed Evidence Result v0 into one offline HTML
  page: `Build(bundle, View{Card, Presentation, Draft})` verifies the bundle,
  gates the root (exactly one Result), checks the Result, and renders only
  when `verify --bundle` calls the bundle VALID; otherwise it returns what it
  found with the page gate's refusal. `FormPayload`/`FormBook` and
  `VerificationPass`/`VerificationClosureWithheld` name `Page.Form` and
  `Page.Verification`. `Page.Permalink` encodes the same
  embedded bundle. Refusals wrap `report.ErrRefused`.
- `SealPage` seals a page's bytes in a book as one `report_page_seal` record,
  stating only what the page itself carries, and makes sure a checkpoint
  covers it; `CheckPage` compares a page file with those seals (`match`,
  `mismatch`, `no sealed record`, `not covered by a checkpoint`) and judges
  the embedded evidence apart, which `InspectPage` does with no book.
- This is the code behind `capsulectl book report build` and `report check`
  (#108), moved from `capsulectl/internal/book`; runnable examples render the
  presentation fixtures, now in `report/testdata/presentation`.
- `report` is its own nested module (released as `report/v<version>`), so
  the root module's requirements and module graph are unchanged. The report
  module requires `evidencebook` v0.8.0, `agent-action-capsule/go` v0.13.1,
  `capsule-cli` v0.1.0-rc23 (a prerelease) and a `capsule-viewer/go`
  pseudo-version, for the Result and page gates and the pinned viewer
  runtime; an importer of `report` gets these in its module graph, with
  capsule-cli's own requirements (cobra, viper, the MySQL driver) as indirect
  ones.
- `capsulectl book report build` and `report check` now run on the `report`
  module (`capsulectl/go.mod` requires `report` v0.1.0), and the plugin's own
  copy is gone. Pages, output and exit codes are unchanged.

## v0.8.0 (2026-10-27)

### Added: `report build --seal` and `report check` (evidencebook#108)

- `capsulectl book report build --seal --profile NAME` seals the written
  page's SHA-256 in the book as one `report_page_seal` record and cuts a
  checkpoint over it. The record's statement holds the page digest, the
  digest of the Evidence Bundle the page embeds and the Result root, and
  nothing else; its `subject_ref` is the bundle digest. A repeat of the same
  page finds its record; `--dry-run` seals nothing.
- `capsulectl book report check --profile NAME --page FILE` compares a page
  file with the book's seals for the bundle it embeds and reports `match`,
  `mismatch`, `no sealed record`, or `not covered by a checkpoint`, with the
  embedded evidence's `verify --bundle` verdict in `verification`, apart from
  the page answer. Exit codes: the evidence's, when it is not VALID (1 INVALID,
  3 INCOMPLETE); else 0 match, 5 mismatch, 3 no seal or none covered yet; 2 for
  a file that embeds no Evidence Bundle (not a report page).

### Added: `capsulectl book doctor [--probe]` (evidencebook#130)

- `capsulectl book doctor` prints the book's `Book.Doctor` findings as
  `{"findings": [...]}`, a list and never a score, and seals nothing. It reads
  the share policy from `--policy` (as `book respond --policy` does; default
  the documented defaults), controller binding records from
  `--controller-binding` (repeatable), and the witness deliveries in
  `book/witness.json`.
- `--probe` asks the book's own responder, the path `book respond` answers
  with no `--requester`, for `checkpoints` and then `history_card/1` as a
  stranger, and verifies both under the profile's own signing and checkpoint
  keys. A profile records no responder address, so the probe goes through
  that path in-process. The book grows by no record and no checkpoint.
- The plugin's metadata declares `doctor`, which capsulectl's own `doctor`
  lists (capsule-cli#459).
- `capsulectl/go.mod` requires the library at `f8de416` (#133). With it,
  `book respond` answers under #120's subject-scoped authorization: the
  plugin's tests now ask for `checkpoints` where they asked for
  `full_history`, which is refused to everyone, and expect `not_authorized`
  for a record subject asked by a requester no record names.

### Added: `Book.Doctor`, a node's check of itself (evidencebook#130)

- `Book.Doctor` returns a list of findings, never a score: what is
  self-attested, whether the latest checkpoint is witnessed, the
  `NOT_CHECKED` properties of received answers, what this book never
  answers, whether a controller binding names the signing key (which binding,
  by digest; its signatures are `NOT_CHECKED`, so the key is never shown
  bound), whether sharing is on, and what a stranger and an identified
  requester would receive under the policy. Whether the policy digest is in a
  commitment is `NOT_CHECKED`: the book publishes no commitment document.
- With `DoctorOptions.Probe`, it asks the node's own responder for
  `checkpoints` and then `history_card/1` as a stranger, verifies both under
  the advertised keys, and reports a mismatch when an answer is refused, does
  not verify, or is not anchored at the latest checkpoint; with no checkpoint
  to verify against, a refusal is `NOT_CHECKED`. Both subjects are public
  under every policy, so a match shows what a stranger is served, not what an
  identified requester is. The identified view is computed from the policy,
  not asked: `Respond` seals a record for every authenticated requester.
  Doctor seals nothing and issues no checkpoint.

### Fixed

- `bookdemo aac-verify` decodes the bundle with `json.Number` as `verify
  --bundle` does, so a bundle holding an `own_capsule` record no longer fails
  graph closure on integer `seq` and `v`; `report build` omits `unmet_claims`
  when the verdict is `VALID` instead of printing the fallback failure
  message (evidencebook#113).

### Changed (breaking): responding is subject-scoped, counterparties by default (evidencebook#114, #120)

- `DefaultSharePolicy` defaults to `history_segments` for counterparties, and
  `prospective` is read as counterparties. A record or exchange subject is
  answered under counterparties only to a counterparty that every record it
  names names, decided before resolution. `range`, `correlation` and
  `full_history` are refused under every tier unless a recipient-specific
  derivation grants them to its recipient (Steven's ruling on #114).

### Breaking: the cadence verifies witness receipts itself (evidencebook#115)

- `Cadence.Witnessed` verifies the receipt against the tick's signed cadence
  checkpoint with AAC's witness verifier (`go/witness.VerifyReceipts`), under
  the new `CadenceConfig.Witnesses` directory, instead of trusting the host's
  check. It now returns a `WitnessCheck`: `VERIFIED` witnesses the tick as
  before; `NOT_CHECKED` (the witness has no directory row or usable key, or
  no directory is configured) changes nothing and is not an error; `INVALID`
  changes nothing and is an `ErrInvalid` naming the reason. Each state
  carries AAC's finding and reason, except a receipt missing a member, which
  is `INVALID` before any check.
- `ImportLegacy` verifies the receipt of each witnessed pre-shelf tick it
  stores or promotes the same way and refuses an import whose receipt is not
  `VERIFIED`, naming the tick. A tick already held witnessed is not checked
  again, so a re-run after a key rotation still imports new ticks.
- Hosts migrate by passing their witness directory
  (`witness.ParseDirectory`) in `CadenceConfig.Witnesses` and reading the
  returned state. Ticks witnessed before this release stay witnessed: they
  were recorded on the host's check.
- The SCITT receipt substrate stub's receipts read `NOT_CHECKED`: they
  register a record identity, which AAC's verifier has no binding for. They
  are still labelled `scitt-receipt-unverified` and never count as witnessed.

### Added: the capsulectl-book agent skill

- `capsulectl/skills/capsulectl-book` is the agent skill for the book verbs
  `request`, `respond`, `close`, `reconcile`, `result build` and `report build`
  (`capsulectl book VERB`), moved out of capsule-cli's `capsulectl` skill
  (capsule-cli#326, capsule-cli#447). It has a `SKILL.md`, an `AGENTS.md`, a
  reference and a scripted demo; CI checks that its verbs are the plugin's and
  runs the demo against `capsulectl` plus a `capsulectl-book` built here.

### Changed: capsulectl-book builds against capsulectl v0.1.0-rc23

- `capsulectl/go.mod` requires capsule-cli at the published release
  `v0.1.0-rc23` instead of the commit it was imported from (e0511c4), so the
  first capsulectl-book release is `capsulectl/v0.1.0-rc23`
  (`capsulectl/RELEASING.md`).

### Added: capsulectl-book, as the nested module capsulectl/

- Released separately, as `capsulectl/v*`: not part of this module's v0.8.0.
  The `capsulectl` plugin over evidence books moved here from capsule-cli
  (capsule-cli#326), imported at capsule-cli commit e0511c4 (capsule-cli#446), as the
  nested Go module `github.com/action-state-group/evidencebook/capsulectl`
  with its own `capsulectl/v*` releases (`capsulectl/RELEASING.md`), each
  taking the version of the capsulectl release it pairs with. It
  requires this library at a version, so it adds nothing to the library's
  own module graph.

### Added: sealing an Evidence Result into a book

- `Book.SealResult` seals a checked Evidence Result v0 as one
  `RecordTypeEvidenceResult` (`evidence_result`) record about its contract,
  reusing a record an earlier run sealed, and cuts a checkpoint when none
  covers it yet. `Book.CheckpointCovers` reports whether the latest
  checkpoint covers a sequence number. Both were capsule-cli's, shared by
  `capsulectl book result build` and the deal plugin's sealed terms Result;
  they move here so the two plugins, which leave capsule-cli for separate
  repositories, keep one sealing path (capsule-cli#326).
  `RecordTypeEvidenceResult` names the record type they seal, which the
  caller's `add` writes (`Book.Append` or `AppendCapsule`). Go only: they compose existing book operations
  and add no wire format.
- `SealResult` is not atomic: reuse, add and the checkpoint run one after
  another, so callers that may seal the same Result concurrently must
  serialize. A failure after the record is committed (an index or automatic
  checkpoint failure) returns the record with the error, so its id is never
  lost.

### Changed (breaking): a deal reconcile over a period with no half is refused

- `RecomputeDealReconcile` returns `ErrInvalid`, and no Result, when the
  period holds no half of either book. Before, it sealed both reconcile
  claims with an empty `evidence`, tallies of zero and verdict `not_met`.
  Evidence Result v0 requires every claim to cite at least one record
  (agent-action-capsule#353).

### Changed (breaking): a derivation cannot be registered again with other declarations

- `Book.RegisterDerivation` no longer replaces a registration whose
  definition document has the same identifier (#86). Registering it again
  with the same recipient and the same sets of forms and fields returns the
  same identifier and changes nothing; with a different recipient, forms or
  fields it is `ErrInvalid`, and the first registration stands. Before, `{}`
  registered for alice and then for bob answered bob, not alice.
- `testdata/derivation/vectors.json` gains `reregistered`, which both
  implementations check.

## v0.7.0 (2026-10-20)

Everything since v0.6.0, with two breaking changes. A record that carries a
correlation identifier is answered under it (#81). A CLL book's `Book.Bundle`
builds through agent-action-capsule's producer, so its bundles carry each
record's Producer Envelope and read VALID under strict verification; a SCITT
receipt book keeps the book's own assembly, so its records carry no Producer
Envelope (#89). JSON with trailing data is now refused: `ErrCorrupt` for
stored capsules and headers, `ErrInvalid` for bundles, bundle extensions and
reconcile halves (#89). The module now requires agent-action-capsule Go
v0.11.0.

### Changed (breaking): a correlation subject reads the header's correlation identifier

For capsule-cli#264, following Steven's direction of 2026-10-19 (PT); the
spec reading is agent-action-capsule#328 O2, still open (#81).

- `Book.Respond` answers a `correlation` subject with the records whose
  header carries that identifier as `correlation.exchange_id`. A record with
  no correlation identifier is still held under its `subject_ref`, so a book
  whose records carry none answers exactly as before.
- **Behaviour change:** a record that carries `correlation.exchange_id` is
  no longer answered under its `subject_ref`. For example, a reconcile half
  filed under `subject_ref` `order-17` with `exchange_id` `ex-9` is now
  answered for `ex-9`, not for `order-17`.
- A record whose correlation carries only a request digest or a twin bracket
  is still held under its `subject_ref`. The two key spaces answer the same
  requested identifier.
- The `subject_ref` authenticated index (`NewSubjectIndex`) still proves the
  records under one `subject_ref`. Its documentation now says that does not
  establish a correlation answer's completeness, and a correlation answer
  carries no verification material, underived or derived.

### Changed (breaking): `Book.Bundle` builds through agent-action-capsule's producer

capsule-emit#338's step for this repository; design note on #84. A CLL
book's bundle is now built by agent-action-capsule's
`bundle.BuildEvidenceBundle` (Go v0.11.0, the new minimum), over an
unexported proof source on the book's own log. The book keeps the disclosure
act: its closure picks the range start and the disclosed records, and it
still builds the overlay and `evidencebook/payloads` and commits the
disclosure record. A SCITT receipt book keeps the book's own assembly.

- **Producer signatures.** Every carried record, ride-alongs included, carries
  its Producer Envelope as `signature` and `key_id`, so a book bundle reads
  VALID under strict verification instead of INCOMPLETE. The recipient sees
  the key of each record's signer, every signer key the book holds included
  (ruled on #84 §4).
- **Closure.** `records_mode` and `missing` are the verifier's: the capsule's
  chain parent and `references[]`. `missing` is in first-seen order. A
  citation below the range start is `ErrCorrupt`.
- **`BundleRequest.ProducerKey`** declares the producer key
  (`producer-key/v1`). The extension itself is now refused in `Extensions`, as
  is `composed/v1`.
- **Refused as `ErrInvalid` before the build:** a `Suppress` name other than
  `agent_input` or `agent_output` (the list is now stated sorted and without
  repeats, in the bundle and the disclosure record alike), a negative
  `ClosureDepth`, a `ProducerKey` that is not 32 bytes, and an extension that
  is not JSON, has no canonical form or nests too deeply for the bundle.
- **`payloads=all`** is refused when a disclosed capsule commits an eligible,
  unsuppressed member the bundle does not reveal (an output with no original,
  or one declared never retained); the error says to use `selected` or to
  suppress that member.
- The `checkpoint` member also states `key_id`, `timestamp`, `prev_size` and
  `prev_root` from the signed statement.

### Fixed: JSON with trailing data is refused

JSON the book reads with trailing data after the value, such as a stray `]`
or `}`, is now refused: as `ErrInvalid` for a bundle in `VerifyBundle`,
reconcile halves and bundle extensions, and as `ErrCorrupt` for stored
capsules and headers. Before, it was read as the leading value.

## v0.6.0 (2026-10-19)

Everything since v0.5.0: the APIs capsule-cli#242 needs to move deals onto
shelf books (#73, #74) and the Deal Reconcile Contract's recompute (#79),
which completes evidencebook#36. No exported identifier is removed or
changed; this release only adds API and fixes the witnessed index.

### Added: the Deal Reconcile Contract's recompute (#79)

evidencebook#36's last acceptance item, for capsule-cli#242 (note §2.10).

- `RecomputeDealReconcile(DealReconcileInput)` recomputes a reconcile
  under agent-action-capsule's Deal Reconcile Contract, `ec:deal-reconcile@1`
  (`DealReconcileContractRef`). It reads each half through its book's
  `HalfMapping` (JSON Pointers onto the six abstract members) and opens
  `field_openings` by half digest. It returns the opening statuses, each
  side's set status, the per-deal states, the tallies, sufficiency and
  verdict per requirement, the optional deal state, and the Evidence Result
  with one `type: reconcile` claim per requirement, which cites no Close.
- Each pairing is decided by `ReconcileHalvesWith` on the two halves
  projected onto the requirement's one field, so a failed opening fails only
  that requirement. The contract's rule 1 (more than one half on a side),
  rule 3's precedence (a missing algorithm, commitment or opening before a
  failed opening; an unsupported algorithm or malformed commitment counts as
  missing) and the set status of a coverage declaration are applied around
  that call.
- A half that is malformed by the contract (an absent or ill-formed
  `deal_id`, `book_id` or `recorded_at`, or a `book_id` that is not its book)
  is an `ErrInvalid` error, never a claim.
- The contract's 14 conformance vectors are vendored from
  agent-action-capsule `2cf9037` with their upstream SHA256SUMS, and every
  expected member is checked.

### Added: import a pre-shelf cadence; list a shelf's records (#73)

evidencebook#36 §2 and §4, for capsule-cli#242's migration.

- `Cadence.ImportLegacy(ctx, LegacyCadence{Logs, Ticks})` carries a cadence a
  pre-shelf writer kept (capsule-cli's `deal_cadence` rows, on the same
  cadence log) into the shelf's, in one transaction: every legacy log counts
  into H, each tick not already held is stored and numbered after the
  cadence's last, witnessed ticks are indexed, and the live rule is applied
  to every registered log. It is re-runnable: a held tick keeps its number
  and is promoted to witnessed when it now carries a receipt. A tick that
  would rewrite a held one, or is older than the newest held, is refused.
- `Shelf.Records(ctx, bookIDs...)` lists the committed records of a shelf's
  books, with each record's retention state and a count of pending tails,
  without opening a book.
- `CadenceConfig.WitnessIDs` queues each cadence checkpoint for those
  witnesses in the checkpoint's own commit; `CadenceConfig.NoJitter` makes
  every tick due exactly `Interval` after the last; `Cadence.Last` returns
  the newest tick.

### Fixed: an unchanged checkpoint is indexed to its newest witnessed tick (#74)

- The witnessed index now keeps the newest witnessed tick that carried a
  log checkpoint, whatever order receipts arrive in, for `Witnessed` and
  `ImportLegacy` alike. It kept the first, so after a host changed its
  witness, `Chain` kept returning the old witness's tick.

## v0.5.0 (2026-10-19)

Everything since v0.4.0: the originals store and per-record retention (#58),
and the deal features of evidencebook#36 (#61, #63, #65, #67, #68). #36's
end-to-end acceptance (a deal on the new book passing
`capsulectl verify --bundle`, an older deal store still verifying, a two-book
reconcile reaching `reconciled`) lands with capsule-cli#242.

- **BREAKING (#58)** for Go callers:
  - `Config.Payloads`, `PayloadResolver`, `PayloadDir` and `OpenPayloadDir`
    are removed. Set `Config.Originals` to an `ArtifactStore` instead
    (`OpenOriginalsFile` opens the JSONL backend), and move an existing
    payload directory's bytes into it once with `MigratePayloadDir`.
  - `Book.Retention(ctx, recordID)` and
    `Book.SetRetention(ctx, recordID, state, reason)` drop their payload
    digest argument: retention applies to the whole record.
  - `LifecycleStatement` drops `PayloadCommitment` (`payload_commitment`);
    a lifecycle record written before that names one is read as applying to
    the whole record.

### Added: a log's witnessed cadence chain for its bundle (#68)

evidencebook#36 §2.

- `Cadence.Chain(ctx, statement)` is capsule-cli's `cadenceChain` for a
  log's checkpoint, member for member, for the `x-cadence-witness/v0`
  bundle extension (`CadenceExtension`): `all` from a witnessed tick that
  carries the checkpoint, else `part` with the newest earlier witnessed
  checkpoint and a consistency proof to it. A profile adds its own members
  (a deal's step counts) and its pending states.
- `Cadence.Witnessed` now takes the receipt the host verified, stored with
  the tick for the chain.
- `testdata/cadence/chain-verified-by-capsule-cli-7a6b101.json` holds an
  `all` and a `part` chain this code built; capsule-cli 7a6b101's own
  verifier (`cadenceClaim`) passes both up to the witness receipt check,
  and fails each when its salt or consistency proof is changed.

### Added: the heartbeat cadence over a shelf, ended logs leaving the tick (#67)

evidencebook#36 §2 and §4.

- `Shelf.Cadence(ctx, CadenceConfig)` runs a profile's heartbeat ticks,
  ported from capsule-cli's `deal tick`. A tick is due on time alone
  (`Interval` 5m ± `Jitter` 1m by default, the next due time drawn after
  each tick). It checkpoints every live log locally at the tick's minute,
  commits the checkpoints as salted leaves of the cadence tree, appends the
  root (and padding to `PadBucket`) to the profile's cadence log, and
  checkpoints that log; the host delivers it to the witness and reports a
  verified receipt with `Cadence.Witnessed`.
- The live set: a log is checkpointed while it has not ended (the profile's
  `Ended` predicate, evaluated when needed) or has grown past the largest
  checkpoint of it a witnessed tick carries. Appends put a log back in the
  same transaction as its record; `Witnessed` takes logs out in one
  transaction, and a late receipt never moves a log back. Tick work is per
  live log; each tick keeps the lifetime count plus one occupied positions
  with seed-derived fillers.
- `Cadence.WitnessedTick` finds a bundle's tick from an index of witnessed
  log checkpoints (the very checkpoint, or the newest earlier one), not by
  scanning ticks. `Book.CheckpointAt` cuts a checkpoint at a given time.
- `Shelf.Legacy` joins a deal log from before the upgrade to the cadence as
  it is (never provisioning one); `LegacyLog.Append` runs the profile's own
  write under the shelf's lock and puts the log back in the live set.

### Added: salted per-field commitments and a three-way reconcile check (#61)

evidencebook#36 §3 (the deal profile on the book); the construction is the
one evidencebook#44 rules a History's deal-level commitments use.

- `Entry.Fields` commits texts by field name, each with a fresh 32-byte
  nonce, as `sha256-jcs-nonce256` (`CommitAlgNonce256`): SHA-256 over
  RFC 8785 of `{"nonce", "text"}`, agent-action-capsule
  presentation-contract §7.2 and capsule-cli's deal records. The header
  carries `field_commitments` (by field name; §7.2's records carry the same
  values as `<name>_commitment` members, so the placement differs and the
  values do not) and `commit_alg`; the openings
  (`{nonce, text}`) are originals in the artifact store, under the
  record's retention, never in the record. `Book.Opening` reads one;
  `VerifyOpening` checks one. Openings are not payloads:
  `payload_commitments` and `ResolvePayload` never include them.
  `schemas/record-header.schema.json` declares `field_commitments` and
  `commit_alg` (and requires them together, with `retention_state`).
  `Get`, `Query` and `Append` return records with their own copies of the
  header's maps and slices, so a caller cannot change what the book trusts.
- Reconcile: `Half` gains `FieldCommitments` and `Opened`. `OpenHalf`
  checks openings against a half's own commitments, and an opening that
  does not open makes the half untrusted (`UNRESOLVED`).
  `ReconcileHalvesWith` takes a `ContentCheck` returning `Agree`,
  `Disagree` or `Undecided`; `Undecided` is `INSUFFICIENT`, so a missing
  opening is never disagreement. `OpenedFieldsAgree(fields...)` needs both
  halves' openings, since each record's nonce is its own.
  `ReconcileHalves` and `Comparator` keep their meaning
  (`Comparator.Check`). `ReconcileInput` gains `Check` beside `Compare`
  (exactly one is set) and `OwnOpenings`/`PeerOpenings`.

### Added: a shelf of books, one log per deal (#63)

evidencebook#36 §1 (the deal profile on the book; one log per deal,
evidencebook#59).

- `OpenSQLiteShelf` opens one profile's books in one SQLite file: each book
  its own CLL log (`OpenCLLSQLite`, many logs in one file, as capsule-cli
  keeps a profile's deal logs) and its records and checkpoints in tables
  keyed by book id, with the profile's one artifact store shared. A deal's
  bundle is built from its book alone, so it carries no other deal's
  records.
- A shelf is the profile's only writer: it holds an exclusive advisory lock
  (`LockPath`, which a host points at its own writer lock) from open to
  `Release`, waiting for it until the context is done, and `Shelf.Open`
  returns one `*Book` per log id for its lifetime.
  `AuthenticatedIndexes` chooses each book's authenticated indexes (an
  empty list gives none, so a deal's log holds no `index_root` records).
  After `Release`, the shelf and its books refuse writes (`ErrReleased`; `Book.Release` now does
  the same for any book, `SetRetention`'s purge retry included).
  `OpenCLLSQLite` provisions only a log the file holds nothing of: a log
  with state that fails to open is reported, never initialized over.

### Added: the cadence tree, byte for byte capsule-cli's (#65)

evidencebook#36 §2 (the heartbeat cadence); the tick and live set come next.

- `cadence_tree.go` ports capsule-cli's cadence tree unchanged: leaf
  `SHA-256(0x00 ‖ JCS{checkpoint_sha256, log_id, salt, size})`, node
  `0x01`, empty `0x02`, filler `0x03 ‖ nonce`, depth 16
  (`CadenceDepth`), the sparse path and fold. `testdata/cadence` holds
  vectors written by capsule-cli 7a6b101's own code, and the port
  reproduces them.
- `TickLeaves` / `TickLeaf` are capsule-cli's stored tick leaves member for
  member, plus `filler_seed` and `filler_count`. `DerivedFillers` keeps a
  tick's occupancy at the profile's lifetime log count plus one when ended
  logs leave the tick, so a bundle's path shows no more than today; a tick
  stores one seed instead of a filler per ended log. `TickLeaves.Tree`
  rebuilds any tick's tree from what it stored; ticks a released build
  stored read unchanged.

### Changed (breaking): payload bytes live in an artifact store (#58)

capsule-cli#236: one originals store, kept per record.

- `Config.Payloads` and `PayloadResolver`/`PayloadDir`/`OpenPayloadDir` are
  removed. `Config.Originals` is an `ArtifactStore`, capsule-emit's
  artifact store contract (`Put`, `Get`, `Purge`); `OpenOriginalsFile`
  opens its JSONL backend, owner-only and synced on every write
  (`SyncedFile` gives a host's file-backed store the same). A store's `Put`
  and `Purge` must be durable when they return. A record with payloads is stored there with its
  capsule and envelope in one `Put`, after it is sealed and before it is
  stored. `MigratePayloadDir` moves a payload directory's bytes into the
  artifact store and changes no record, log entry or checkpoint; a record
  the store already holds without a payload the directory still has is an
  error, never skipped. It folds lifecycle records as `Retention` does: a
  record whose latest state is DELETED is not stored, and a payload an
  earlier per-payload deletion named is left out.
- Retention is kept per record. `Book.Retention(ctx, record)` and
  `Book.SetRetention(ctx, record, state, reason)` lose their payload
  digest, `LifecycleStatement` loses `payload_commitment`, and `DELETED`
  purges the record's originals. The dedupe-aware deletion is removed: each
  record keeps its own copy.
- A retention commitment holds every record it covers at `LEGAL_HOLD` until
  its `until`, so `SetRetention(..., DELETED, ...)` returns `ErrLegalHold`.

### Added: caller-sealed records and kept replies (#58)

- `Book.AppendCapsule`: a capsule its caller seals is the record itself,
  carrying its header in the `evidence_record_header` member
  (`RecordHeaderMember`), sealed under the book's writer lock and signed by
  the book's signer. `VerifyBundle` reads such a header from the capsule.
  A bundle discloses such a record's originals bound to its capsule's
  `agent_input` or `agent_output` digest as those members, so a neutral
  verifier matches them against the capsule.
- `RecordResponse` keeps the reply's octets as the response record's
  payload; `Book.ReplyOctets` reads them back.

## v0.4.0 (2026-10-19)

Everything since v0.3.0.

### Changed: one I-JSON reader and JCS, typed key sets, plain methods (#57)

- **BREAKING:** the UCP adapter reads its retained JWK Set from the new
  trust-policy field `key_sets`, not from `pins`.
  - `adapter.TrustPolicy` gains `KeySets map[string]json.RawMessage`
    (`key_sets`), one retained key set per name the adapter documents, kept
    as the JSON value it was written as.
  - Policy files must move `"pins": {"ucp.keys": "<JSON string>"}` to
    `"key_sets": {"ucp.keys": {...}}`, the JWK Set (or bare array) as a JSON
    value. A v0.3.0 `ucp.keys` pin is not read: the key check reports
    `NOT_CHECKED` with a detail that names `key_sets`.
  - Go callers: the exported constant `ucp.PinKeys` is renamed
    `ucp.KeySetName` (value unchanged, `"ucp.keys"`), and a policy built in
    code sets `KeySets["ucp.keys"]` instead of `Pins["ucp.keys"]`.
- x402 `payload_form` and ACP `object_form` now FAIL on invalid UTF-8 and on
  an escaped lone surrogate, instead of reading them as U+FFFD. All adapters
  share one I-JSON (RFC 7493) reader and one RFC 8785 serializer in
  `adapter/internal/ijson`, which adds no public API.
- Report JSON is no longer HTML-escaped: `PropertyResult.MarshalJSON` and
  `evidencebook adapt -explain` write `<`, `>` and `&` as themselves, so a
  method such as `relying party policy <id>` matches `-declare`.
- `docs/ADAPTERS.md` documents `key_sets` and the shared reader.

### Not in the Go module

- The Rust crate's store traits, received log and served summary (#56)
  shipped separately as `crates/evidencebook-v0.0.6`.

## v0.3.0 (2026-10-18)

Everything since v0.2.0.

### Added: the ACP and UCP adapters

- `adapter/acp`: the Agentic Commerce Protocol 2026-04-17 checkout session,
  completed session with order, order event and delegated payment token,
  after agent-action-capsule `spec/adapters/acp-v0.md` (2ef8aeb4). ACP signs
  none of them, so the adapter supports possession of exact octets only.
  - `octets_digest` is checked against a settlement-records leg's wrapped
    entry digest, or against the relying party's `acp.carried_digest` pin
    for a standalone adapt. The method names which.
  - `object_form` validates against ACP's JSON Schema, vendored by SHA-256.
    A completed session validates whole against JS-CHK, and an order
    event's data against OAS-WH `EventDataOrder`.
  - Native checks, each with `detail` `{"check", "object"}`:
    `checkout_session_signature`, `order_signature` and
    `delegate_payment_signature` are `NOT_PRESENT`. `order_event_hmac`, the
    webhook's shared-secret HMAC, is `NOT_CHECKED`, or `NOT_PRESENT` without
    the header.
  - It reads a settlement-records leg (wrapped types as proposed by acp-v0
    A-3, unregistered), a JSON body, an MCP JSON-RPC result, or an HTTP
    message. `evidencebook adapt acp`.
- `adapter/ucp`: the UCP adapter declaration v0 (agent-action-capsule
  `spec/adapters/ucp-v0.md`) for UCP v2026-08-25.
  - The checkout carrying `ap2.merchant_authorization` is checked natively:
    a detached JWS (ES256, ES384 or ES512) over the RFC 8785 form of the
    checkout without `ap2`, under a `keys[]` copy that the relying party
    retained and supplies in its trust policy.
  - An Order Event Webhook request held whole is checked with RFC 9421 and
    RFC 9530. A checkout without AP2, and an order body held alone, report
    `native_check` `NOT_PRESENT`: they prove possession only.
  - Objects are validated against UCP's JSON schemas, which are copied
    unchanged and pinned by SHA-256.
  - An operation response held whole adds `ucp.response_signature`. This
    is the RFC 9421 signature on the response, reported as its own
    property and outside the object's checks. An order, or a checkout
    without AP2, stays `NOT_PRESENT` whatever that signature says.
  - `evidencebook adapt ucp`.
- New dependency: `github.com/santhosh-tekuri/jsonschema/v6` v6.0.3 (JSON Schema
  2020-12, ACP and UCP schema validation), which brings in `golang.org/x/text`.

### Changed

- The ACP and UCP adapters, `docs/ADAPTERS.md` and the UCP vector pin cite the
  merged agent-action-capsule declarations (#300 `75009695`, #301 `2ef8aeb4`).
  The vendored UCP vectors are byte-identical to that commit.
- `docs/PRD-EVIDENCE-INTEROP.md` records M3 as landed for x402, UCP and ACP.

## v0.2.0 (2026-10-17)

Everything since v0.1.1.

### Added: foreign-evidence adapters, starting with x402

`docs/ADAPTERS.md` describes the adapter interface and how an adapter reports.

- `adapter`: one interface for every adapter. `Name` and `NativeObject` (the
  FR-19 declaration as data). `Check(raw, TrustPolicy)` returns profile §7.1
  reports. A protocol's named native checks are reported as `native_check`
  with the check's name in `detail` (`NativeCheckResult`, `CheckName`,
  `FindCheck`). `TrustPolicy` carries pins, keys, a clock and `recorded`
  observations. `Evaluate` maps the checks a requirement rests on to its
  status, sufficiency and verdict:
  - rows 5 and 6 for a FAIL, by whether the requirement is the check or is
    only supported by it;
  - `NOT_PRESENT`, `NOT_CHECKED` and `INCONCLUSIVE` as profile §8.1 rows 3-4,
    pending a profile row.
- `adapter/x402`: the x402 adapter declaration v0 (agent-action-capsule
  `spec/adapters/x402-v0.md` at `3c778daa`), reproducing its vectors
  (`vectors/adapters/x402/`) exactly. Each check is a `native_check` report
  with detail `{"check", "object"}` (`adapter.NativeCheckReport`), and the
  table includes `authorization_window`. The recorded chain observation has
  the node's result shapes.
  - It reports the thirteen checks of the declaration's §7 table.
  - The payer signature is checked by EIP-712 recovery under the policy's
    domain. A mismatch is `INCONCLUSIVE` unless the policy says `eoa`.
  - Settlement is checked from a recorded transaction lookup, including the
    validity window at block time, and is `NOT_CHECKED` offline.
  - Payee receipts: version 1, and version 2 under either open proposal.
  - Three input forms: a settlement-records leg (with the content check of
    each wrapped object and leg cross-checks), the bare payment payload, and
    an HTTP header block.
  - Fixtures are constructed with published development keys.
- `cmd/evidencebook`: `evidencebook adapt x402 [-policy file] [-explain]
  <file | ->` prints the reports as JSON and exits 1 on any `FAIL`.
  `-explain` adds a human-readable explanation to each report, and
  `-declare` prints the adapter's declaration.
- New dependencies: `golang.org/x/crypto` (Keccak-256) and
  `github.com/decred/dcrd/dcrec/secp256k1/v4` (public-key recovery).

### Added: the third-party verifier guide

`docs/THIRD-PARTY-VERIFIER.md` is new in this release. §1 to §5 are a path
for testing evidencebook's service-evidence responses with your own verifier,
reproduced by `test/interop/answer`.
`docs/PRD-EVIDENCE-INTEROP.md`, the evidence interop product requirements
draft, is new too.

`docs/THIRD-PARTY-VERIFIER.md` §6 covers the personal-evidence disclosure
that the third-party verifier test also requires: a History at the Basic level
of the Personal-Agent History Profile v0, with the conformance vectors
published at agent-action-capsule `0b7b1825` (`vectors/personal-history-basic-v0/`,
12 cases). It says how to reproduce the vectors' responder run, the result
specified for each case, and how to report the History apart from the
service-evidence response.

- `test/interop/personal-history` is the corpus's `producer/main.go`,
  unchanged. Its test checks that it writes the corpus's `responder-run.json`
  byte for byte (`run_sha256` `f7d77d56…`), and that every value the guide
  quotes is the corpus's (`testdata/vectors.json`, pinned by digest).
- CI: a `personal-history` job reproduces the run, rebuilds the corpus from it
  with the corpus generator, and runs the corpus test, with counts per case
  class. The `interop-profile` job moves to the same agent-action-capsule
  commit, at which `vectors/interop-profile-v0/` is unchanged.
- The service-evidence part (§1 to §5) moves to the same agent-action-capsule
  commit, so the guide pins one commit. Its results follow the 53-case vectors
  that CI runs. The positive class's row `envelope-7` is `UNKNOWN`, `UNKNOWN`,
  `not_evaluable`, where the earlier vectors gave `null`. The four
  signed-absence cases are routed under missing evidence. A test pins every
  case and result the §5 table quotes against those vectors
  (`test/interop/answer/testdata/`, pinned by digest).

### Added: the Rust `evidencebook` crate

The Rust implementation moved here from checkpointed-local-log with its
history (action-state-group/capsule-emit#290 stage B): `rust/evidencebook/`
in a `rust/` workspace, depending on `checkpointed-local-log` 0.3.1 from
crates.io. Rust CI (`rust.yml`: vocabulary gate, format, Clippy, tests,
rustdoc, package checks) and a crates.io publisher (`publish-rust.yml`,
`crates/evidencebook-v*` tags, separate from the Go module's `v*` tags) come
with it. The crate's own releases (0.0.4 and 0.0.5 so far) are in
`rust/evidencebook/CHANGELOG.md`.

### Changed: the Evidence Request protocol comes from agent-action-capsule

The request draft's protocol logic now lives in
`github.com/action-state-group/agent-action-capsule/go/evidencerequest`
(v0.8.0), next to `draft-mih-agent-evidence-request-00` and its conformance
vectors (action-state-group/agent-action-capsule#262). evidencebook builds on
it: request parsing and validation, the JSON and CBOR encodings and digests,
resolution (`Decide` with evidencebook's share policy, derivations and refusal
policy as its `Policy`), reply parsing, refusal and envelope signing, and the
CLL proof checks and encodings. The `Book`-bound responder and requester,
storage, and the MCP and A2A carriages stay here.

- **API.** Unchanged for callers: `EvidenceRequest`, `Subject`, `Coverage`,
  `Freshness`, `Refusal`, `Anchor`, `VerificationEntry`, `Envelope`, `Reply`
  and `Message` are now aliases of the package's types (same fields), the
  reason, subject and media-type constants are the package's values, and
  `EncodeRequest` and `ParseReply` errors still match `ErrInvalid`.
  `ErrInvalid` is now `evidencerequest.ErrInvalid` itself, so errors from the
  aliased types' own methods (`Refusal.Verify`, `Envelope.Verify`) match it
  too; its message reads `evidencerequest: invalid` instead of
  `evidencebook: invalid`.
- **Behaviour.** Stricter where the package is: a JSON request or reply with
  an unpaired UTF-16 surrogate escape is malformed instead of being decoded
  with U+FFFD, and a CLL inclusion or consistency proof deeper than the MMR can
  be is refused instead of panicking.

### Changed: sealed with `github.com/action-state-group/capsule-emit/go` v0.3.0

evidencebook now imports `github.com/action-state-group/capsule-emit/go`
v0.3.0 instead of `github.com/action-state-group/capsule-emit-go` v0.1.0, which
is archived. Go treats the two paths as different modules, so a build that
uses capsule-emit with evidencebook needs the new path too.

- **Wire.** A new record's capsule carries `spec_version`
  `draft-mih-scitt-agent-action-capsule-05` instead of `-04`, so its record id
  (capsule id) differs from what the previous writer sealed for the same
  entry. The third-party verifier guide quotes the new pins and record ids of
  `test/interop/answer`.
- **Old records.** `-04` records keep verifying and keep their ids
  (`testdata/legacy-citation-purpose/` is still `-04`).

### Breaking: record capsules no longer carry the link type as `citation_purpose`

Every link on an appended record used to be sealed as a `references[]`
entry with `citation_purpose` set to the link type (`cites`, `supersedes`,
`closes`, `acknowledges`, `rebuts`, `adjudicates`). Those are Evidence
Layer link types (agent-action-capsule `spec/REGISTRY.md` §18), not
registered citation purposes (§11). The entry now carries no
`citation_purpose`, which the Capsule draft allows (`-05`, "Cross-record
references": a `references` entry MAY carry it). No link type is mapped to
a citation purpose.

- **Wire.** A new record's capsule differs from what the previous writer
  sealed for the same entry, so its record id (capsule id) differs too.
  The header, including `links[].type`, is unchanged; it stays the one
  place the link type is recorded, committed through `agent_input_digest`.
- **Old records.** Records already sealed keep verifying and keep their
  ids: nothing here reads `citation_purpose` back (link types are read from
  the header), and a verifier reports an unregistered value as
  informational, never as a rejection. A book written by the previous
  writer opens, takes new records and bundles both
  (`testdata/legacy-citation-purpose/`, `TestLegacyCitationPurposeRecordsStillVerify`).
- **Conformance.** New CI job `registry-conformance` runs the AAC
  producer-side check `agent_action_capsule.registry_conformance` (AAC
  #241, pinned to its merge commit `7fabe9a5`)
  over every capsule a book seals with each link type and a bundle
  (`test/interop/capsules`), and requires the legacy records to fail it.

### Evidence interoperability profile: A2A carriage

`Book.A2A` returns an `A2AServer` that carries the evidence request exchange
over A2A 1.0 (JSON-RPC binding) as profile `evidence-interop/0` §11.4.4
writes it (agent-action-capsule `spec/interop-profile-v0.md` at main
`1ea8f75`). It is a carriage only: `Respond` answers, and the canonical
Artifact is the one the native stream and MCP get for the same request
octets.

- **Declaration.** `AgentCard` lists one extension,
  `https://datatracker.ietf.org/doc/draft-mih-agent-evidence-request/`, with
  `required` false and `Book.Manifest` as its `params` (byte for byte the
  manifest `evidence_manifest` serves), `application/cbor` and
  `application/json` as default modes, and no skill. The card is the same
  for every caller and carries nothing about what the book holds.
- **Request and reply.** `SendMessage` with `A2A-Version` `1.0` and the
  extension in `A2A-Extensions`, whose `Message` is `ROLE_USER`, names the
  extension and holds one `raw` part of one of the two media types, is
  answered by handing the decoded octets to `Respond` unchanged. The reply,
  envelope or refusal, is a `TASK_STATE_COMPLETED` `Task` with one `Artifact`
  marked with the extension URI and one `raw` part of the request's media
  type.
- **Authorization.** `Handle(ctx, request, authenticated)` takes the
  requester the host's A2A security scheme authenticated, the same value as
  `RespondOptions.AuthenticatedRequester`. Nothing A2A carries is read as an
  identity: not an Agent Card, `metadata`, `tenant`, `contextId` or
  `messageId`.
- **Not a request, not a refusal.** A `data` or `text` part, more than one
  part, another media type, a `taskId`, another role, a missing extension or
  version, or an unwanted output mode get a JSON-RPC or A2A error, which a
  requester treats as a transport condition. No task is ever left rejected
  or failed in place of a refusal.
- **No task state, no SDK.** No task is kept: `GetTask` and `CancelTask` find
  none and `ListTasks` lists none, so no task is visible to another client.
  Identifiers are 128 random bits. Streaming, push notifications and the
  extended card are declared off and answered with A2A's errors. The JSON-RPC
  surface is implemented with the standard library and the package's strict
  JSON decoder; the host supplies the HTTP endpoint and its authentication.
- **Conformance.** The reference verifier now runs every carriage vector
  over this responder's native, A2A and MCP replies (`carriage-invariance`,
  and the A2A and MCP negative halves of §11.4.8 as mutations of its
  replies); none is skipped. CI checks the canonical Artifact is
  byte-identical across the three.

### Evidence interoperability profile: MCP carriage

`Book.MCP` returns an `MCPServer` that carries the evidence request exchange
over MCP 2026-07-28 as profile `evidence-interop/0` §11.4.5 writes it
(agent-action-capsule `spec/interop-profile-v0.md` at main `a726b9f`). It is
a carriage only: `Respond` answers, and the canonical Artifact is the one the
native stream gets for the same request octets.

- **Tools.** `tools/list` lists exactly `evidence_manifest` and
  `evidence_request`, with the profile's input and output schemas, fixed
  descriptive text and no `x-mcp-header`; the list is the same for every
  caller. `evidence_manifest` returns `Book.Manifest` as its
  `structuredContent`, byte for byte the manifest served elsewhere.
  `evidence_request` decodes the base64url `request`, hands the octets to
  `Respond` unchanged, and returns `{"reply", "media_type"}` with `isError`
  false, for an envelope and for a refusal alike.
- **Authorization.** `Handle(ctx, message, authenticated)` takes the
  requester the host's transport authenticated, the same value as
  `RespondOptions.AuthenticatedRequester`. Nothing in the MCP message is
  read as an identity: not `_meta` (`clientInfo` included), not an argument,
  not the connection.
- **Not a request, not a refusal.** Arguments outside the schema, an unknown
  tool, a missing or other protocol version, a batch or a malformed message
  get a JSON-RPC error, which a requester treats as a transport condition.
  Notifications get no response. Carriage members (`_meta`,
  `inputResponses`, `requestState`, the JSON-RPC id) never reach `Respond`.
- **No SDK.** The MCP surface the profile needs is `server/discover`,
  `tools/list` and `tools/call` over JSON-RPC 2.0, implemented here with the
  standard library and the package's strict JSON decoder. The host supplies
  the transport (stdio or Streamable HTTP) and its authentication.
- **Conformance.** The reference verifier now runs the carriage vectors over
  this responder's native and MCP replies (`carriage-invariance`, and the
  MCP negative halves of §11.4.8 as mutations of its replies); CI checks the
  canonical Artifact is byte-identical across the two. (The A2A-only
  carriage vectors were skipped until the A2A carriage, above.)

### Evidence interoperability profile (responder)

`Respond` now implements the responder side of the Minimum Evidence
Interoperability Profile `evidence-interop/0` (agent-action-capsule
`spec/interop-profile-v0.md`, read at main `6cae247` and the conformance
vectors at `5abc0da7`), over the request map of
`draft-mih-agent-evidence-request-00`. It implements only what the profile
defines.

- **Wire.** Requests are read in JSON or deterministic CBOR (`Message`: octets
  and media type) in the draft's shape: a one-member subject map,
  `expected_pin` as a digest, `min_freshness` as a size or a time. Unknown
  members are ignored; duplicate members, trailing bytes and case-variant
  names are not members. The profile's validation order decides the reason,
  so both coverage members or neither is `coverage_unsatisfiable`. The
  request digest is over the octets as received. All 33 `request.json` and
  18 of 19 `resolution.json` vectors pass (the 19th describes a log with no
  positions, which a Checkpointed Local Log cannot be).
- **Envelope.** An answer is the profile's signed envelope (`Envelope`):
  `profile`, `request_digest`, `subject`, `derivation`, `anchor` (`digest`,
  and `freshness` under `min_freshness`), `artifact_digest`, `verification`,
  `responder` and `issued_at`, signed in JCS, with the Artifact and the
  verification material beside them. The reply is in the request's encoding.
  The anchor is a checkpoint named by the SHA-256 of its signed statement.
- **Canonical Artifact.** A `record` answer is the record's own octets, proven
  with the profile's `cll-checkpoint`, `cll-inclusion-proof` and
  `cll-consistency-proof` material. Other forms use the stream binding's
  member names. No product-named member and no producer self-report.
- **Derivations.** `history_card/1` is served for `full_history` and
  `checkpoints`, to anyone. A recipient-specific projection is a derivation
  named by the digest of its definition (`RegisterDerivation`), answered only
  to its recipient, with only its declared fields.
- **Disclosure hygiene.** Every artifact is scanned against its declared field
  set and for the book's principal and counterparty references before
  release. Records of answered requests and of disclosures are never served.
- **Cost and abuse.** `Config.Responder` (`ResponderPolicy`): per-requester
  rate limits, request and answer size caps (`policy_declined`), the
  `uniform` refusal policy, `deadline_unmet`, and `retention_expired` for a
  lapsed retention commitment (`CommitRetention`). Unauthenticated and
  malformed requests never grow the log or force a checkpoint.
- **Absence.** `RecordAbsence` writes the profile's absence record
  (`AbsenceRecord`) and takes the route from the committed request.
- **Discovery.** `Manifest` returns the profile's history-free manifest.
- **SCITT stub.** Its receipts are never served as checkpoints or proofs;
  its bundle inclusion evidence is labelled `scitt-receipt-unverified`.

### Breaking

- `Respond(ctx, Message, RespondOptions)` returns `(Reply, Record, error)`.
  The old JSON request shape (`subject.kind`, `expected_pin` as
  `{root, mmr_size}`, `min_freshness` as `{size, time}`), `ArtifactResponse`,
  `Response`, `Pin` and `ParsePin` are removed. `range` positions are
  zero-based log positions.
- `RecordResponse` takes the reply `Message` as received.
  `OutcomeArtifactFailed` is now `artifact_verification_failed`;
  `refusal_nonconformant` records a signed refusal with an unregistered
  reason. `ResponseStatement.ArtifactKind` is gone; `NotChecked` lists the
  properties the profile gives no method for.
- An answer is no longer an Evidence Bundle and never carries record headers.
  Header fields are disclosed only through a registered derivation. Holder
  disclosures stay on `Bundle`, checked with `VerifyBundleAnswer`.
- An unauthenticated `min_freshness` request no longer makes the book
  checkpoint: it is answered from an existing checkpoint or refused
  `coverage_unsatisfiable`.
- `AbsenceStatement` is replaced by `AbsenceRecord`.

### Security

- `Respond` now fails closed. Protected subjects (everything except
  `checkpoints` and the `history_card/1` derivation) are answered only to a
  requester the transport has authenticated, passed in the new
  `RespondOptions.AuthenticatedRequester`.
  An unauthenticated caller gets only public subjects; every other request is
  answered with a signed refusal, reason `not_authorized`. This holds under
  every `history_segments` tier, including `peers`.
- A declared requester id is no longer trusted. `RespondOptions.RequesterID`
  is deprecated and ignored: it selects no relationship and grants no scope.
  Counterparty scope comes only from an authenticated identity that matches a
  `counterparty_ref`; a `counterparty_ref` value alone grants nothing.
- Requester ids are no longer stored in answerable records. The
  `evidence_request_answered` record no longer carries `requester_ref` (the
  field is removed from `AnsweredStatement`), in any form. It still records the
  request digest, subject kind, outcome, reason, relationship class and anchor.

### Breaking

- Callers that relied on `RequesterID` to unlock answers must now
  authenticate the requester at the transport and set
  `AuthenticatedRequester`. Without that change, those callers receive
  `not_authorized` for every subject except `checkpoints` and the
  `history_card/1` derivation.
- Records sealed before this change are immutable and still contain the
  `requester_ref` they were written with. Operators of books with such
  history should take that into account before serving `full_history` or
  `range` subjects that cover it.

### Changed: the CLL Go module moves to `checkpointed-local-log/go`

evidencebook imports `github.com/action-state-group/checkpointed-local-log/go`
v0.1.0 instead of `github.com/action-state-group/cll-go`. Go treats the two
paths as different modules.

### Fixed: a bundle's checkpoint states its log id

- A book's bundle writes `checkpoint.log_id`, the log id its checkpoint
  statement signs (`BundleCheckpoint.LogID`). capsulectl's `verify --bundle`
  up to v0.1.0-rc8 required it and failed every book bundle without it.
- `VerifyBundle` refuses a stated `checkpoint.log_id` other than the signed
  one when the checkpoint is authenticated, and one that is present but not
  a non-empty string (`ErrInvalid`). A bundle that states none reads as
  before.
