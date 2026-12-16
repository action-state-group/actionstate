# Next Goose demo build: ARD + UCP + AP2 (evidencebook#2011)

Status: design note, 2026-12-16. Decides the open points of
[#2011](https://github.com/action-state-group/evidencebook/issues/2011) and splits the build into
PRs. It changes no code.

Read at evidencebook `536b9f03b` (main). Scenario B
([#1920](https://github.com/action-state-group/evidencebook/pull/1920)) and the P3 fixes
([#2017](https://github.com/action-state-group/evidencebook/pull/2017)) are open, so their files
are marked **pending** below and must be re-read once they merge. Sources: Steven's ruling and
acceptance list in #2011, Sherlock's plan
(`action-state-ops` `neutral/_work/goose-ard-ucp/GOOSE_DEMO_ARD_UCP_AP2.md`), and
`agent-action-capsule` `docs/interop/ucp-extension.md` at `9964193c` (the protocol-neutral names,
AAC PR 1001), cited here as "AAC §n".

Path labels: **existing** (on main now), **pending** (an open eb-1818 PR adds it), **new** (this
build adds it).

## 1. What already exists (reuse before building)

| Need | Owner and what is there | Gap |
|---|---|---|
| UCP object checks (checkout, order, AP2 mandate match, evidence-link member) | capsule-evidence `go/store/adapter/ucp`, re-exported by `adapter/ucp/facade.go` (`ExtensionMember`, `PropELMandateMatch`, `PropELMandateSig`, `PropELDealCheckout`, ...) | The reader of the neutral record names is [capsule-evidence#940](https://github.com/action-state-group/capsule-evidence/issues/940), open. The demo needs it before it can read `commerce.deal`. |
| The extension's schema, example generator and checker | agent-action-capsule `schemas/ucp-extension-v1.json`, `schemas/generate_ucp_extension_examples.py`, `schemas/check_ucp_extension_examples.py`, `vectors/ucp-extension/` (AAC PR 1001) | Acceptance 2 needs the completed checkout validated by UCP's own validator with our member in it; the AAC checker is the starting point, UCP's validator is not yet run anywhere in this repository. |
| Recording an AP2 mandate or checkout in a deal | `capsulectl/internal/deal/deal_wrapped.go:80-86` already wraps `ap2.checkout-mandate`, `ap2.payment-mandate` and the two receipts | Nothing signs a mandate in the demo. |
| History card, evidence requests, rules limits | `examples/ard/flow.py` (`fetch_card`), `limits.py`, `adjudicator.py` (evidence request wire form) | Limits and sample deals are in msat. |
| Witness stamps | `examples/ard/party.py` (cadence 1m, `CADENCE_INTERVAL`), `capsulectl/internal/deal/deal_cadence.go`, `witness_check.py`, `countersigner.py` | One witness endpoint per profile (`p.Checkpoint.Endpoint`, `deal.go:1282`); on-demand stamps in the agreement path (below). |

Nothing new is invented where a row names an owner: the build reuses the adapter and the AAC
checker, and the gaps above are the work.

## 2. Acceptance groups mapped to code

Paths are repository-relative. "Owner" is where the behavior must change.

| Group | Today (file and line read) | Change | Owner and files |
|---|---|---|---|
| **1 Profile and catalog** | The listing carries `product` and a `catalog` link (`ard.py:50-52`); the buyer checks the offer against the stand-in (`ard.py:115-141`, `_catalog_check`); the stand-in is `catalog.yaml` read by `cast.py:37-40` and served by `stage.py` (`CATALOG_ORIGIN`, `stage.py:52`); `sellers/*.yaml` name a catalog product; each seller's MCP app has `deal_put`, `deal_list`, `deal_get`, `ard_get`, `deal_withdraw`, `deal_allowance` only (`seller_mcp.py:233-264`) | The listing points to the seller's `/.well-known/ucp`; each seller serves `search_catalog`, `lookup_catalog`, `get_product`; the buyer's agent searches by product and shows the seller's price; the main run never reads `catalog.yaml` | existing: `ard.py`, `cast.py`, `stage.py`, `seller_mcp.py`, `buyer.py`, `desktop_server.py` (`ard_find_sellers`, `ard_show_listing`), `hosted/endpoint.py`, `sellers/alder.yaml`, `sellers/kestrel.yaml`; new: `ucp_profile.py`, `ucp_catalog.py` |
| **2 UCP checkout** | Order placed by `deal_put`/`deal_get` file swaps; payment by `pay.py` rails (`LightningRail`, simulated), approval is the `Question("Approve this payment", ...)` at `buyer.py:558` | `create_checkout`/`update_checkout`/`complete_checkout` on the seller; the buyer compares UCP total, the signed agreement and her approval; the completed checkout carries `org.agentactioncapsule.shopping.evidence_link` | existing: `seller_mcp.py`, `buyer.py`, `flow.py`, `desktop_server.py` (`ard_pay`, line 1455); new: `ucp_checkout.py`, `ucp_pay.py` (simulated UCP payment handler, labelled) |
| **3 AP2** | No mandates | Both mandates signed only after her approval; the deal record points to the exact checkout mandate; changed total, deal id or missing mandate stop the purchase | new: `ap2_signer.py`; existing: `buyer.py`, `desktop_server.py` (`ard_pay`); seller-side check reuses `adapter/ucp` |
| **4 Delivery and dispute** | Delivery through the seller's signed record (`flow.py:812` `delivery_record`, `buyer.py:747` `take_delivery`); disputes `adjudicator.py`, `buyer.py:916`; hosted sellers refuse (`hosted/endpoint.py:161`) | `get_order` shows delivery and the `order` member links our record; the buyer checks the record's digest and the seller's key and reports a swapped record as not matching; the 150-of-200 dispute is unchanged | existing: `seller_mcp.py`, `buyer.py`, `flow.py`; new: `ucp_order.py`; `adjudicator.py` untouched |
| **5 Negotiated price** | Counter-offers are scenario B: pending `offer_terms.py`, `buyer_b.py`, `seller_b.py`, `authorize.py`, `scenario_b/` (#1920) | The agreed counter-offer becomes the checkout total; any other total is refused (decision 3.1) | pending base; touches `buyer_b.py`, `seller_b.py`, `ucp_checkout.py` |
| **6 Witness and checkpoints** | The cadence is 1 minute (`party.py:64-67`); but `party.py` stamps on demand (`party.py:394-402`, `tick --now`), the deal tool stamps the agreement at once when the other side's proof is missing (`deal/open.go:471-476`), and `desktop_server.py:1587` and `receipt.py:61` take a stamp before a report; the on-demand message says the witness sees the minute (`deal_cadence.go:27-29`) | Stamps only on the schedule: remove or defer every on-demand stamp in the main run; the agent says it is waiting for the next checkpoint; a test compares stamp times with the schedule | **shared Go code**: `deal/open.go`, `capsulectl/internal/deal/deal_cadence.go`, `deal_v1_agree.go`; demo: `party.py`, `desktop_server.py`, `receipt.py`, `seed.py:169`, `adjudicator.py:413`, `witness_check.py`, `RUNBOOK.md` |
| **7 Two witnesses and a countersign** | One witness per profile (`deal.go:1282`); `ard_countersign` exists (`desktop_server.py:1609`), `countersigner.py` | A second stamp from an outside witness, one countersignature, both reached through the record's proof link and verified by the buyer's agent; the buyer keeps copies | **shared Go code**: `capsulectl/internal/deal` (a list of witnesses), `capsulectl` profile config (capsule-evidence `cli/profile.go`, upstream); demo: `party.py`, `countersigner.py`, `screens.py`, `receipt.py`; spec: the proof file is AAC §13 |
| **8 Seller check and evidence request** | History card read and checked against her rules (`flow.py:117`, `limits.py`); the evidence request exists for the adjudicator (`adjudicator.py:100`) | The seller's `history_card` link in its UCP profile (AAC §14) is how she finds the card; one run where her rules need more and the buyer sends the seller an evidence request first; refusal or silence stops the purchase with a reason | existing: `buyer.py`, `limits.py`, `flow.py`, `desktop_server.py`, `ard.py`; new: `ucp_profile.py` (card link) |
| **Whole build** | One purchase shows twice (agreement and merchant deal record) | One purchase appears once on the History card; the runbook's main path uses no deprecated piece; the demo says the sellers are demo sellers and the payment is simulated; names follow AAC PR 1001 | `flow.py`, `screens.py`, `RUNBOOK.md`, `README.md`, `reset.py`, `seed.py` |

Group 6 also says regular stamps must continue with no stop after 2 idle hours. I did not find
such a stop in `party.py`, `capsulectl/internal/deal/deal_cadence.go`, or the pinned capsule-evidence
`cli` and `store` packages (searched for "idle"), so PR 6 starts by locating it, or recording that
there is none and the box holds already.

## 3. Decisions on the open points

### 3.1 Linking an agreed offer to its checkout

**Choice: the seller issues a single-use UCP discount code with the agreed price, and assigns the
deal id when that code is applied.** The buyer's checkout total must equal the agreed
counter-offer; any other total is refused (acceptance 5).

Why:

- AAC §4 gives the request half only `buyer_card`. A deal id in the request needs a new extension
  version, which is an AAC spec change and a one-way door. This note stays inside the published
  version.
- The deal id already lives in the response half, which the AP2 checkout mandate covers (AAC §4,
  rules 1 to 4). So the seller assigning it when it recognises the code costs no schema change and
  is authorised by Maya's mandate.
- UCP's discount extension has code submission and rejected codes with error codes
  (`docs/specification/shopping/extensions/discount.md`, release `v2026-08-25`). It does not state
  single-use limits, so the single-use rule is the demo seller's own policy and is tested by the
  second-use refusal.

If the first implementing PR finds the discount extension cannot carry a code bound to one deal,
it stops and asks Steven for a new extension version; nothing else in the build depends on the
answer.

### 3.2 HTTPS for local sellers

**Choice: hosted sellers are the real UCP endpoints over HTTPS (they already serve TLS through the
Cloud Run mapping, `hosted/DESIGN.md:26`); the all-on-one-Mac run accepts loopback only and says so
on screen.** The buyer's UCP client refuses plain `http` for any host that is not `127.0.0.1`,
`localhost` or `[::1]` (the same set `seller_mcp.py:323-327` already treats as local), and the demo
screen says "local demo seller, no HTTPS".

Why: a local certificate means installing a root into the person's trust store, a setup step the
runbook should not carry; the buyer's client is our code, so a labelled loopback exception does not
weaken what the demo proves. Acceptance 2 (the schema validator) does not depend on transport.

### 3.3 Disputes on hosted sellers

**Choice: keep disputes local-only in this build.** The 150-of-200 dispute (acceptance 4) runs in
the local run, where `adjudicator.py` already ends it in a ruling. The hosted refusal
(`hosted/endpoint.py:161`) stays, with its line updated to name the local run.

Why: a hosted adjudicator is its own piece of work that `hosted/DESIGN.md:148` left out (it names
"#526-p2"; [evidencebook-skills#526](https://github.com/action-state-group/evidencebook-skills/issues/526)
is closed, so no open issue tracks it), the box says the dispute "still" ends in a ruling, and no group
2 to 8 box needs a hosted dispute.

### 3.4 The ECDSA mandate signer

**Choice: a separate ES256 (P-256) key per buyer profile, held in a new `ap2_signer.py`, that signs
a mandate only inside the approval handler after Maya's yes.** It is not an MCP tool, so the agent
cannot call it. It is separate from the Ed25519 deal keys, and only its public key goes in the
profile's key set.

Why: AP2 v0.2 needs ECDSA (#2011); the existing deal keys cannot sign it; and the cheapest
structural guarantee for "the agent cannot sign without approval" is that no tool reaches the key.
The test calls the signer path without an approval and expects a refusal. Seller-side verification
reuses `adapter/ucp` (section 1).

### 3.5 The composition capsule check

**Choice: a check-only PR after group 4, no capsule built unless the check passes.** It tests that
the deal record, which cites both the mandate and the completed checkout (AAC §6), can serve as
the join the composition draft requires, using a completed purchase from the run.

I did not find the composition draft's text in `agent-action-capsule` (`spec/`, `docs/`) or
`company-internal-all`, so I do not assert what it requires beyond Sherlock's plan: one shared
action digest, which UCP and AP2 objects do not carry. The PR reads the draft at a pinned revision
first; if the join does not hold, it files the gap on the draft's repository and the build ships
without the capsule, as Sherlock's plan allows ("the demo works without it").

### 3.6 The second witness

Steven's ruling
([comment](https://github.com/action-state-group/evidencebook/issues/2011#issuecomment-7784370168)):
use Laurent Lemonnier's or Fabio Ramos's transparency service; if neither is ready, send a PR into
one and run one witness for now.

What I found:

- **Laurent Lemonnier**: `Laurent-Lemonnier/dps-scitt-decision-layer` documents `ts.isoluce.net`,
  a SCITT transparency service. It takes COSE Signed Statements and returns RFC 9162 receipts, and
  its registration policy refuses a statement whose issuer key is not a configured trust anchor
  (its `READERS-AND-WITNESSES.md`, `interop/registration-vectors/README.md` vectors R10, R11). It
  lists no independent watcher yet, and says its own `temoin` witness shares its operator. Our
  witness, `witness.agentactioncapsule.org`, is already listed there as another log holding the
  same records.
- **Fabio Ramos (Infoblox)**: I found no public repository or service. The meeting records say only
  that Fabio is a contact (`company-internal-all` `meetings/ethan-steven-2026nov24.md`, spelling
  unconfirmed).

**Choice: ts.isoluce.net, via the "one witness for now, PR into it" path of the ruling.** Neither
service takes our checkpoints today: ts.isoluce.net needs our key in its trust anchors and our
checkpoint wrapped as a Signed Statement (the AAC statement forms in AAC §6 and §13 are the model).
The build therefore:

1. PR W1 (spike, no demo change): submit a test statement of ours to a test instance with the
   registration vectors, and send Laurent the PR or issue he asks for (his page's "To be listed as
   a witness" steps) naming our witness key as an issuer. If he accepts, W2 proceeds with two
   witnesses.
2. If he has not accepted when W2 is otherwise ready, the demo ships with one witness and group 7's
   two-witness boxes stay open; the screens still show witness and countersign separately.

Whether Fabio's service exists is a question for Steven, not something this note decides (section
6). Neither screen calls a witness independent while Action State runs it.

## 4. PR split

Start: PRs 1920 and 2017 merge. Each PR below is filed as a sub-issue of #2011 and re-reads its
pending paths on the merged main. Shared Go changes (PR 6) sit in `capsulectl/` and are separate
from demo PRs so they merge on `capsulectl`'s own checks.

Every PR repeats two regression checks: the screen says the sellers are demo sellers and the
payment is simulated, and the Lightning run still passes (section 5). Hand runs are in Goose
Desktop only, per the fixed rules.

| # | PR | Files | Acceptance boxes | Hand-run steps | Depends on |
|---|---|---|---|---|---|
| 0 | Pin the neutral names | `go.mod` and `capsulectl/go.mod` pins, the AAC schema `ucp-extension-v1.json` copy | Whole build: names from AAC PR 1001 | none | [capsule-evidence#940](https://github.com/action-state-group/capsule-evidence/issues/940) |
| 1 | Dollars, with the simulated rail kept | `seed.py`, `limits.py`, `flow.py`, `pay.py`, `sellers/*.yaml`, `screens.py` | none directly; sample deals and her limits in dollars so a dollar deal counts | fresh setup; start the run; find sellers; check limits in dollars | 0 |
| 2 | UCP profile and catalog | `ard.py`, `cast.py`, `stage.py`, `seller_mcp.py`, `hosted/endpoint.py`, `buyer.py`, `desktop_server.py`, `sellers/*.yaml`, new `ucp_profile.py`, `ucp_catalog.py` | Group 1 (both boxes), group 8 box 1 (the card link) | find a product she was not told about; read the price; confirm `catalog.yaml` was not read | 1 |
| 3 | UCP checkout and negotiated price | `seller_mcp.py`, `buyer.py`, `buyer_b.py`, `seller_b.py`, `flow.py`, new `ucp_checkout.py`, `ucp_pay.py` | Group 2 (both boxes), group 5 | order at the listed price; order at a counter-offered price; change each of total, agreement, approval | 2, #1920 |
| 4 | AP2 mandates | new `ap2_signer.py`; `buyer.py`, `desktop_server.py`, `seller_mcp.py` | Group 3 (all three) | approve and complete; deny and confirm no mandate; tamper total, deal id, drop a mandate | 3 |
| 5 | Delivery, `get_order` and dispute | `seller_mcp.py`, `buyer.py`, `flow.py`, new `ucp_order.py`, `hosted/endpoint.py` (refusal line) | Group 4 (both boxes); Whole build: one purchase once on the History card | deliver, read `get_order`, swap a record, run the 150-of-200 dispute to a ruling | 4 |
| 6 | Stamps on the schedule only | `deal/open.go`, `capsulectl/internal/deal/deal_cadence.go`, `deal_v1_agree.go`; demo `party.py`, `desktop_server.py`, `receipt.py`, `seed.py`, `adjudicator.py`, `RUNBOOK.md` | Group 6 (all five) | run a purchase with a clock reading the stamp times; the agent's wait message; leave the demo open past 2 hours | none (can run beside 2 to 5) |
| 7 | Second witness, countersign and proof link | `capsulectl/internal/deal` (a witness list), `party.py`, `countersigner.py`, `screens.py`, `receipt.py` | Group 7 (all five) | one purchase with both stamps and the countersign; take one witness down; the owner's opt-in; delete the seller's copy and still dispute | 6, W1 outcome (3.6), AAC §13 proof file |
| 8 | Evidence request before buying | `buyer.py`, `limits.py`, `flow.py`, `screens.py`, `desktop_server.py` | Group 8 boxes 2 to 4 | normal run sends none; the strict-rules run sends one and goes on; a refusal stops the purchase with a reason | 2 |
| 9 | Runbook, deprecations and labels | `RUNBOOK.md`, `README.md`, `reset.py`, `catalog.yaml`, `stage.py` | Whole build: the runbook's main path uses no deprecated piece; Lightning run passes | the whole RUNBOOK from a fresh setup, and the Lightning run | 2 to 8 |
| 10 | Composition check (check only) | a test and a short doc; no demo change | none; Sherlock's plan, "composition capsule" | none | 5, 3.5 |
| W1 | Witness spike | none in the demo | prerequisite of group 7 | test statement to a test instance | none |

Group 6 does not wait for the UCP PRs; PR 6 is the only one with a change outside `examples/ard/`
that is not the extension schema, so it merges as its own PR.

## 5. The Lightning run: frozen pieces

The Lightning run keeps the old pieces it needs, gets no new features, and is labelled the older
version (#2011). Frozen, and not edited by PRs 1 to 9 beyond what a shared signature forces:

- `catalog.yaml` and `ard.py`'s `_catalog_check` path (`ard.py:99-141`), the `/catalog/...` routes
  in `stage.py`, and the `catalog` feed role (`feeds.py:20`).
- msat prices and `LightningRail` in `pay.py`; `limits.py`'s msat limits stay for this run only.
- The `deal_put` and `deal_get` order step as the ordering step, and the approval dialog as the
  only proof of payment approval.
- The run's runbook section stays, relabelled.

The main run reaches the dollar and UCP paths only; a `rail=lightning` run takes the frozen paths.
PR 9 removes a frozen piece only once nothing uses it.

## 6. Questions for Steven (marked, not decided here)

1. Does Fabio Ramos's transparency service exist, and where? If it does and takes our checkpoints,
   it may replace ts.isoluce.net as the second witness.
2. Is a new AAC extension version acceptable if the discount code cannot carry the agreed deal
   (3.1)? That is an AAC spec change and goes to Steven and Sherlock.
