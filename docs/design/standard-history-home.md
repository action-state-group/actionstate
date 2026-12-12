# evidencebook#1503: the company home of the Standard History derivation and checker

Design note for [evidencebook#1503](https://github.com/action-state-group/evidencebook/issues/1503),
the company-side prerequisite of
[agent-action-capsule#866](https://github.com/action-state-group/agent-action-capsule/issues/866).
Written 2026-12-10 CST at evidencebook `3ea5bd83`, agent-action-capsule `c37f241b`,
capsule-evidence `404a55b6`, capsule-cli `466e85ff` and capsule-viewer `dd89f0b6`; file
references are to those commits. This is step 1 of 2: it decides the home and files the moves.
Step 2 moves the code, one issue per repository (§6).

## 0. The bar and who decides

- **The bar** (agent-action-capsule#866): "Done when: the code lives at the company home,
  consumers pin it there, and this repository no longer ships it". This note leaves the bar
  open: it decides the home and gives every move an owner. The bar is met after step 2 and
  #866's removal.
- **The ruling it rests on:** Steven ruled on 2026-12-09
  ([agent-action-capsule#853](https://github.com/action-state-group/agent-action-capsule/issues/853))
  that the specs outside the AAIF proposal live at the company spec home.
  `standard-history-v0` is one of them (agent-action-capsule
  `scripts/check_moved_to_company.py:20-32`); this repository holds it as
  `spec/standard-history-v0.md`, with its vectors in `testdata/standard-history-v0/` and
  `testdata/standard-history-reader/`. Ops records the move as u1706 (Steven, 'go for 2', ops
  `neutral/inbox.md:2267`), with the reference code that implements the moved specs. The
  layout doc's `show` row (`donated-and-company-oss-layout-2026-12-04.md:134`) still lists
  `standard_history` and `standard_history.py` under AAC; it predates u1706, which governs.
- **The layering it must keep:** the ruled donation layout (company-internal-all
  `business-model/donated-and-company-oss-layout-2026-12-04.md`, "The picture"; u1654, u1658,
  u1659, u1702) puts capsule-evidence, agent-action-capsule (AAC), checkpointed-local-log and
  scitt-cose in the donated layer and company OSS on top, and "nothing below ever imports
  anything above". The capsulectl base, `verify` included, moves to capsule-evidence
  ([capsule-cli#717](https://github.com/action-state-group/capsule-cli/issues/717),
  [split estimate](https://github.com/action-state-group/capsule-cli/issues/717#issuecomment-7434003178)).
- **Who decides:** repository placement is engineering's (asg-rules tracking.md, AR-041);
  Sherlock2 confirms it against the layout. The Go package and Python module this note adds are
  new in evidencebook, so Steven is asked (§7).

## 1. What there is today

The code, in AAC:

| Language | File | Lines | Imports from AAC |
|---|---|---|---|
| Go | `go/standardhistory/standardhistory.go` | 1,320 | `go/canonical` |
| Python | `python/agent_action_capsule/standard_history.py` | 606 | `.canonical.too_deep` |
| TypeScript | `ts/src/standard-history-reader.ts` (exported from `ts/src/index.ts:13`, `ts/src/browser.ts:21`) | 1,054 | `./json.js`, `./nesting.js` |

Its tests are already here: Go in `standardhistory/vectors_test.go` and
`standardhistory/reader_vectors_test.go` (package `standardhistory_test`, importing AAC's
package); Python in `python/tests/test_standard_history_v0_vectors.py` and
`test_standard_history_reader_vectors.py`; TypeScript in `ts/test/standard-history-reader.test.ts`,
which ci.yml's company-specs job copies into an AAC checkout and runs there
(`.github/workflows/ci.yml:1350-1362`).

Who imports it (found with `git grep` on each repository's `main` at the commits above, and an
organization code search):

| Repository | Layer | Go | Python | TypeScript |
|---|---|---|---|---|
| evidencebook | company | `dealprofile/` (3 files), `capsulectl/internal/deal/` (8), `capsulectl/scripts/studioreplay`, `agentact` test, `facade.go:19` (re-exports `store.DeriveStandardHistory`, `:636-639`) | `python/evidencebook/evidence.py:21`, `python/deal/tests/test_deal.py:583,593,647` | the CI job above |
| capsule-evidence | **donated** | `go/store/`: `cadence_standard_history.go`, `interop_standard_history.go`, `disclosure_policy.go`, `standard_history_material.go`, `staple.go` and 7 tests | `python-store/capsule_emit_store/book.py:28,500-503`, `staple.py:19,151` | none |
| capsule-cli | **donated** after #717 | `cli/verify_history_frame.go:14` (`IsStandard`, `CheckAs`, the four tokens) | none | none |
| capsule-viewer | company | none | `examples/standard-history/cases.py:34`, `witness_cases.py:31` (fixture scripts) | none (it has its own checker, §3.3) |

Two more copies no import switch reaches: capsule-evidence's Rust port of `derive_card` and the
store's responder (`rust/capsule-emit-store/src/standard_history.rs`, used by `respond.rs:25`,
`answer.rs:90`), and capsule-viewer's own TypeScript and JavaScript card checkers
(`ts/src/standard-history-card.ts`, `src/capsule_viewer/static/standard_history_card.js`, which
`capsulectl/internal/book/assets/standard-history/` copies).

The donated store's use is small. Go `go/store/` names `Policy`, `Deal`, `AsOf`, `Window`,
`Check`, `CheckAs`, `Derive`, `Properties`, `Pass`, `Fail` and two tokens; Python names
`derive_card` and `check_card`.

## 2. The problem

Two edges cross the layering the wrong way once Standard History is company code:
capsule-evidence's stores import it to derive the card they serve and to check a stapled card,
and capsulectl's `verify history` imports it to check a card it receives. Moving the code into
capsule-evidence would keep a company format shipping in the donated layer, which is what #866
removes. Moving it into evidencebook while those two keep importing it would make the donated
layer import company OSS, and, because evidencebook imports capsule-evidence (`facade.go`), a
cycle in Go and Python.

So the home is company side, and the donated consumers **drop** the import rather than re-point
it. The company host supplies the card, and a company checker checks it, through interfaces of
neutral types in the donated code (§4).

## 3. The home

### 3.1 Go: `github.com/action-state-group/evidencebook/standardhistory`

The package moves whole into `standardhistory/` in the root module, beside the two vector tests
already there, which then test it in-package. It keeps its name, its API and its one AAC import
(`go/canonical`); the root module already requires AAC `go v0.27.0` (`go.mod`), so the module
graph gains nothing. `dealprofile` (Go package `dealprofile`) maps x-deal-v0 deals into its
`Deal` and is a consumer, not the home: the card is not x-deal-v0 specific (x-deal-v1 deals feed
the /3 card, `capsulectl/internal/deal/deal_standard_history3.go`). When evidencebook is renamed
actionstate (u1687, folders `engine/ packs/ compiler/ judge/ deal/ report/ skills/ vectors/
examples/`), the package goes to `deal/`, beside the deal profiles whose deals it counts, and its
import path changes once more; the Python module follows it.

### 3.2 Python: `evidencebook.standard_history`, in the distribution `capsule-evidencebook`

The module moves to `python/evidencebook/standard_history.py`. `capsule-evidencebook` is on
PyPI, so capsule-viewer's scripts can pin it, and it already depends on
`agent-action-capsule>=0.20,<0.21` (`python/pyproject.toml:27`) for `canonical.too_deep`. The
package re-exports every `capsule_emit_store` module under its own name
(`python/evidencebook/__init__.py`); the store has no `standard_history` module, so the names do
not collide. `evidencebook_deal.standard_history` (the x-deal deal entry,
`python/deal/evidencebook_deal/standard_history.py`) stays where it is and imports the new module.

### 3.3 TypeScript: capsule-viewer's checker, and the AAC reader is deleted, not moved

No package imports the AAC reader: the code search finds it only in AAC and in this repository's
CI test. capsule-viewer, company OSS (the layout's `report/`), already checks the card in
TypeScript (`ts/src/standard-history-card.ts`, 1,226 lines). Moving the reader here would keep
two company TypeScript checkers of one card, so the recommendation is that capsule-viewer's
checker is the one TypeScript implementation, and the AAC reader is deleted. This reverses the
Standard History part of capsule-viewer#854, which plans to import AAC's reader and delete the
viewer's copy; the viewer's step-2 issue supersedes that part, and #854 keeps its dating functions.

That checker does not yet carry the reader's coverage. Its parity test reads `vectors`,
`vectors-3`, `vectors-4` and `vectors-5` but not `vectors-2`
(`ts/test/history-view-module-parity.test.ts:127-132`), and it tests an integer with
`Number.isInteger` (`ts/src/standard-history-card.ts:334-345`), where the reader's test tells
`2` from `2.0` under strict JSON and covers ordering and reading past the safe-integer range
(`ts/test/standard-history-reader.test.ts:103-131,205-253,256-399` here). So the viewer's issue
is done only when its TypeScript entry passes every case of `standard-history-v0` (all five
files) and `standard-history-reader`, with each path's own expectation as the reader test states it: on the plain path `deal-asset-scale-spelled-2.0` is skipped and a separate test expects its recount to PASS (`:88-100`, `:219-242`), and on the strict path it is an input error, not a FAIL (`:120-131`), keeps the exact-number ordering tests that sit outside the vectors (`:219-242,351-399`), and its
shipped JavaScript module (`src/capsule_viewer/static/standard_history_card.js`) still agrees
with it. If it cannot, the fallback is to move the reader into an unpublished `ts/` package
here, run directly by this repository's CI. Either way the new runner is in CI before the old one is removed (§6, item 8).

### 3.4 Rust: same problem, outside #1503's languages

The Rust store's port and responder cross the layering the same way as Go's and Python's. The
recommendation is the same shape: the store takes the card through the seams of §4 and the port
moves to this repository's `evidencebook-deal` crate (which already maps the deal entry,
`rust/evidencebook-deal/src/standard_history.rs`); the Rust staple receiver, which checks `/1` and `/3` card members itself (`rust/capsule-emit-store/src/staple.rs:191-217`), takes the checker of §4.2. Today it accepts a signed `/3` card whose members are all present but whose `window.months` is malformed, reporting `card_form_checked=false` (`go/store/staple3_test.go:137-152`, `rust/capsule-emit-store/src/staple.rs:681-703`); under §4.2 that card is not checked rather than accepted. Leaving Rust out would keep the company
format in the donated layer after step 2, so the recommendation is that it joins step 2 under the
same rules; #1503 names Go, Python and TypeScript, and the coordinator decided (2026-12-12) that
the Rust copy joins step 2 as its own issue (§6, item 9).

## 4. The neutral seams (shape, not code)

Every donated use, its owner after the move, and the seam between them. "Host" is the code that
opens the book or shelf: today evidencebook's root package and `capsulectl/internal/deal`.

### 4.1 The stores (Go `go/store`, Python `capsule_emit_store`)

| Use today | After the move |
|---|---|
| The store derives the card from `StandardHistorySource.Inputs`, which returns AAC's `Policy` and `[]Deal` (`go/store/interop_standard_history.go:26-46,67-124`; Python `book.py:470-509`) | The host registers, per derivation token, a function from the derivation input to the card's bytes: the anchor checkpoint (digest and time), the time of the same snapshot's first checkpoint (the card's `since`, SH §5.1, `spec/standard-history-v0.md:227`; today `view.checkpoints[0]`, `interop_standard_history.go:80`), and the servable records the anchor covers. The host returns the card's JCS bytes, already checked by its own checker. The rules stay: the result depends on its arguments only, so the card does not depend on who asks; Go calls it without the book's lock (`interop_standard_history.go:39-46`), and Python calls it under the lock, so it must not call back into the book (`book.py:474-475`). The store keeps the gate (`interop_respond.go`), the anchor, the reply envelope and the seal; a token with no function stays `derivation_unsupported`. |
| `doctor` builds the card and compares it with the policy in force through `StandardPolicy()` and `StandardHistorySource.HolderKind` (`go/store/doctor.go:240-254,606-628`) | The same registration carries a second host function, from (the built card, the policy bytes in force) to a mismatch text or none; the store keeps the probe and the report line. |
| The cadence anchor gives `standardhistory.AsOf` beside the tick and its extents (`go/store/cadence_standard_history.go:24-92`), and the bundle path runs a disclosure precheck over those extents (`standard_history_material.go:120-164`) | The store keeps the tick, the extents and the precheck, and gives the as-of as plain fields (the cadence checkpoint's digest and time, the first checkpoint's time); the host maps them into its `AsOf`. |
| `CheckStandardHistoryMaterial` (`standard_history_material.go:240`) verifies a handed bundle with private store code (`verifyHandedBundle`, `checkpointFromStatement`, `MaterialRecord.payloads`; `:176-189,289-417`), pinning the checkpoint key and checking witness receipts, then checks and recounts the card | The store keeps the bundle verification and record extraction and gives evidencebook the verified coverage and records through a neutral call; evidencebook checks the card and recounts. |
| `DisclosurePolicy.StandardPolicy` (`disclosure_policy.go:187-200`), `DeriveStandardHistory` | Move to evidencebook; they read only public store values. |
| The token strings route requests: the responder gate and manifest special-case `/1` (`interop_respond.go:449-469`, `interop_manifest.go:67-77`); a staple's producer allows `/1` and its receiver `/1` and `/3` over `full_history` (`staple.go:45-60`, `staple.py:41-55`) | The store keeps these protocol identifiers and their allow-sets (producer and receiver differ) as plain strings; only the card's meaning moves. Registration replaces only the lookup of the card's implementation; the gate's conditions stay (an authenticated requester, `/1` only over `full_history`, the share-policy switch; `interop_respond.go:140-150,449-483`). |

### 4.2 Cards someone else made

| Use today | After the move |
|---|---|
| `CheckStaple(s, holder)` (`go/store/staple.go:197`) and `check_staple(s, holder)` (`python-store/capsule_emit_store/staple.py:104`) are free functions a receiver calls with no Book; on a `/1` or `/3` card they refuse any FAIL property (`staple.go:251-262`, `staple.py:146-154`) | The caller passes a card checker (bytes and token in; accept, refuse or not checked out, with property rows the store passes through without naming them). evidencebook's `CheckStaple` and Python `evidence.history` (`python/evidencebook/evidence.py:237-248`) pass the company one, so their callers see today's results and property output. The result has distinct states: checked and passing, checked and failing, checker error, and no checker. Only accept returns success; today's FAIL test (`staple.go:251-262`) becomes the company checker's, and a malformed answer, an error or a missing checker never returns success. The company entry points keep today's results: evidencebook's Go `CheckStaple`, and Python `evidencebook.check_staple` and `evidencebook.staple.check_staple` (re-exported from the store today, `python/evidencebook/__init__.py:16-29`), which evidencebook must then define itself. Regression cases: signed staples whose `/1` and `/3` cards are malformed. |
| `verify history` routes `standard_history/1`, `/3`, `/4` and `/5` (not `/2`) and checks the card with AAC's `CheckAs` and `IsStandard` (`cli/verify_history_frame.go:29-44,292-313`) | The core hands the reply's card bytes and token to a checker a plugin declares, and keeps its signature, binding and verdict logic. The presentation handshake (`cli/plugin.go:415-430`, `cli/plugin_presentations.go`) carries assets only, so the capsule-cli issue defines the contract first, inside these rules: a checker loads only from the built-in trusted roots, as presentations do, never from `CAPSULECTL_PLUGIN_ROOTS` (`cli/plugin_presentations.go:40-44`), since its answer decides ACCEPTED; a token two plugins declare is a load error; a checker that fails or answers invalidly makes the card not checked; and the checker, not the core, decides acceptance (today's rule is AAC's `IsStandard`, `standardhistory.go:1311-1319`, applied at `cli/verify_history_frame.go:269-312`): it answers accept, refuse or not checked, with property rows the core prints without naming them, so no company property name or acceptance rule stays in donated code. A missing, failing or malformed answer is not checked. Not checked is not failed: `verify history` reports it as not accepted with nothing failed, exit 3, as it already does for an inference-service History it cannot fully check (`cli/command.go:623`), and its message names only the derivation token, no company plugin or product. The built-in check is removed only after the new plugin has passed all four tokens and the missing, conflicting and invalid cases. The book plugin declares the four routed tokens; routing `/2` would be a behavior change needing its own confirmation. Release checks run a core and a book plugin of matching versions. |

What a staple check and `verify history` report when no checker is present is a product
question, asked of Sherlock2 (§7). The recommendation: the card is reported as not checked, which
is distinct from failed, and the verdict never accepts it (a check that could not run is never a
pass); the company release always ships the book plugin, so its users
see today's behavior.

## 5. The import graph after the moves

Arrows point from importer to imported; donated code is marked (D). "capsulectl core" is the
capsule-cli `cli` package as capsule-cli#717 trims it, not the whole capsule-cli module, which
still requires capsule-viewer through `presentationplugin` (`go.mod:5-9`,
`presentationplugin/plugin.go:9-10`).

```text
Go
  evidencebook/capsulectl ─► evidencebook (root) ─► evidencebook/standardhistory ─► AAC go/canonical (D)
                        └──► capsulectl core (D) ─► capsule-emit/go (D) ─► AAC go (D)
  evidencebook (root) ─► capsule-emit/go store (D)
Python
  capsule-evidencebook (evidencebook.standard_history) ─► agent_action_capsule.canonical (D)
  capsule-evidencebook ─► capsule_emit_store (D) ─► agent_action_capsule (D)
  capsule-viewer fixture scripts ─► capsule-evidencebook
TypeScript
  capsule-viewer (its own checker); nothing imports a Standard History module from AAC
```

No arrow leaves the donated layer upward: `capsule-emit/go`, `capsule_emit_store` and the
capsulectl core import no evidencebook package and no Standard History code. No cycle:
`evidencebook/standardhistory` imports only the standard library and AAC `go/canonical`, and AAC
imports no ASG module but checkpointed-local-log (AAC `go/go.mod`).

## 6. The moves, in order

Each item is one issue in its repository, in merge order: every API is added before its callers
switch and removed only after. A later item may be built and reviewed before an earlier one
merges; only its merge follows. Each merge that moves a pin is checked at the pin it lands on:
the root module, the nested `capsulectl` module (`capsulectl/go.mod` pins the root) and a fresh
Python install. Python pins are exact: `capsule-evidencebook-deal` requires
`capsule-evidencebook==0.1.0` (`python/deal/pyproject.toml:22`) and CI installs
`capsule-emit-store==0.0.2` (`.github/workflows/ci.yml:1163,1201-1204`), so item 1 moves the deal
pin to the version holding the module and item 4 to a store version holding the seams, each pinned
by commit in CI until the next release. The published manifests then require those versions as
minimums (the deal package the evidencebook release with the module; evidencebook the store
release with the seams), each released after what it requires and checked by a fresh install
from the package index alone; releases follow the batch release rule, not one per item. Each issue's own plan review settles its code-level detail;
this note fixes the owners, the seams and the order.

1. **evidencebook: receive the code.** The Go package and Python module of §3, with the vector
   tests here switched to them, a temporary parity test against AAC's copy on every vector, and
   the Python nesting test AAC holds (`python/tests/test_json_nesting_vectors.py:175-182` there).
   Switch only the consumers whose values never reach the store: `python/evidencebook/evidence.py`
   and `python/deal`. The Go consumers (`dealprofile`, `agentact`, `facade.go:241-245,616-639`,
   `capsulectl/internal/deal`, `capsulectl/scripts/studioreplay`) pass these types to or from
   the store (`StandardHistorySource`, the cadence `AsOf`), so they switch in item 4.
2. **capsule-cli: the checker contract of §4.2**, with the built-in check kept.
3. **capsule-evidence: add the seams of §4** in the Go and Python stores beside today's
   Standard History API, so nothing breaks while the host switches.
4. **evidencebook: the host switches** to those seams from its own package, after a pin bump:
   the root facade (its type aliases and forwards), `dealprofile`, `agentact`, then
   `capsulectl` and the book plugin's declaration of the four tokens (§4.2). The names Python
   re-exports from the store today (`StandardHistorySource`, `derive_standard_history` and the
   rest, through `python/evidencebook/__init__.py:16-29`) come from evidencebook's own module.
5. **capsule-cli: remove the built-in check** and the AAC `standardhistory` import.
6. **capsule-evidence: remove the old Standard History API** and its AAC `standardhistory`
   import; evidencebook bumps its pin. The store's tests keep the gate, anchor, seal and refusal
   behavior with fixed cards from a registered function, and the reply vectors the Go responder
   test writes and Python and Rust read (`interop_standard_history_vectors_test.go:69-79,112-139`,
   `python-store/tests/test_standard_history_respond.py`,
   `rust/capsule-emit-store-interop/tests/standard_history.rs`) stay byte for byte, written from
   fixed card bytes per scenario (the `person` and `node` cards) and no registration for
   `no-source`; evidencebook keeps the end-to-end and material tests with the real checker.
7. **capsule-viewer:** the TypeScript coverage of §3.3; the two fixture cutters
   (`examples/standard-history/cut_fixtures.sh:34-46`, `cut_witness_fixtures.sh:24-31`, which
   run `python3 -I` over an AAC checkout's `python/`) install `capsule-evidencebook` at a commit
   or release holding the module instead, and on regeneration the deterministic parts (the cases, cards and blocks) are byte-equal while the re-signed bundles verify with the same visible fields; `cut.json` records the evidencebook version used.
8. **evidencebook: the book plugin's vendored card module** (`capsulectl/internal/book/assets/standard-history/`, from viewer `go/v0.32.0` per `SOURCE.txt`, packed by `capsulectl/scripts/release-build.sh:96-104`) is refreshed from the viewer release that carries item 7, and the packed plugin's pages are checked. In the same PR, CI stops copying and running `standard-history-reader.test.ts` in the AAC
   checkout (`.github/workflows/ci.yml:1350-1362`; the other moved sets stay until their own
   moves) and drops item 1's temporary parity test. After item 7.
9. **capsule-evidence and evidencebook, Rust:** §3.4, its own issue (the coordinator's decision, 2026-12-12).
10. **agent-action-capsule#866** then deletes the three files, their exports (`ts/src/index.ts:13`,
    `ts/src/browser.ts:21`, the `ts/scripts/check-package.mjs` entries) and its nesting test's
    Standard History case.

## 7. Asks

- **Sherlock2, placement (a what for the company layout):** the home is evidencebook (§3); the
  donated consumers drop the import through the seams of §4; and what a staple check and
  `verify history` report with no checker present (§4.2).
- **Steven, new kind of thing:** the Go package `evidencebook/standardhistory` (its directory
  holds only its tests today) and the Python module `evidencebook.standard_history` are new in
  this repository (evidencebook CLAUDE.md, Rules). Recommendation: approve; they are AAC's
  existing package and module at their company home, with no new format or API. Their import
  path changes once more when evidencebook becomes actionstate (u1658, u1659, u1687).
