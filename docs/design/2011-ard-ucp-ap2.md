# Next Goose demo build: ARD + UCP + AP2 (evidencebook#2011)

Status: design note, 2026-12-16. Decides the open points of
[#2011](https://github.com/action-state-group/evidencebook/issues/2011) and splits the build into
PRs. It changes no code.

Read at evidencebook `536b9f03b` (main). Scenario B
([#1920](https://github.com/action-state-group/evidencebook/pull/1920)) and the P3 fixes
([#2017](https://github.com/action-state-group/evidencebook/pull/2017)) are open, so their files
are marked **pending** below and must be re-read once they merge. Sources: Steven's ruling and
acceptance list in #2011, Sherlock's plan
(a private working document, cited here as "Sherlock's plan"), and
`agent-action-capsule` `docs/interop/ucp-extension.md` at `9964193c` (the protocol-neutral names,
AAC PR 1001), cited here as "AAC §n".

Path labels: **existing** (on main now), **pending** (an open eb-1818 PR adds it), **new** (this
build adds it).

## 1. What already exists (reuse before building)

| Need | Owner and what is there | Gap |
|---|---|---|
| UCP object checks (checkout, order, AP2 mandate match, evidence-link member) | capsule-evidence `go/store/adapter/ucp`, re-exported by `adapter/ucp/facade.go` (`ExtensionMember`, `PropELMandateMatch`, `PropELMandateSig`, `PropELDealCheckout`, ...) | The reader of the neutral record names is [capsule-evidence#940](https://github.com/action-state-group/capsule-evidence/issues/940), open. The demo needs it before it can read `commerce.deal`. The adapter does not verify an AP2 mandate: it records the mandate signature as not checked ("the platform key is not an input", `go/store/adapter/ucp/evidence_link.go:615`) and does not read an SD-JWT (`:618`); AAC §12 (lines 656-659) also uses synthetic JWS. Real AP2 signing and verification are new work (PR 4). |
| The extension's schema, example generator and checker | agent-action-capsule `schemas/ucp-extension-v1.json`, `schemas/generate_ucp_extension_examples.py`, `schemas/check_ucp_extension_examples.py`, `vectors/ucp-extension/` (AAC PR 1001) | Acceptance 2 needs the completed checkout validated by UCP's own validator with our member in it; the AAC checker is the starting point, UCP's validator is not yet run anywhere in this repository. |
| Recording an AP2 mandate or checkout in a deal | `capsulectl/internal/deal/deal_wrapped.go:80-86` already wraps `ap2.checkout-mandate`, `ap2.payment-mandate` and the two receipts | Nothing signs or verifies a mandate in the demo. |
| History card, evidence requests, rules limits | `examples/ard/flow.py` (`fetch_card`), `limits.py`, `adjudicator.py` (evidence request wire form) | Limits and sample deals are in msat. |
| Witness stamps | `examples/ard/party.py` (cadence 1m, `CADENCE_INTERVAL`), `capsulectl/internal/deal/deal_cadence.go`, `witness_check.py`, `countersigner.py` | One witness endpoint per profile (`p.Checkpoint.Endpoint`, `deal.go:1282`); on-demand stamps in the agreement and ruling paths (group 6). The cadence's tick leaves are salted per-log checkpoints (`go/store/cadence.go:648-680`), not the proof-file form of AAC §13 (stamps with an inclusion proof of the record's `capsule_id`, and `record-proofs/1` countersignatures). No builder of that file is in this repository: `record-proofs/1` appears in agent-action-capsule's vectors, schema and its example generator and checker (`stamp`, `countersign` and `proof_file` in `schemas/generate_ucp_extension_examples.py:288-300`), which are the reference to assess before specifying the builder. |

Nothing new is invented where a row names an owner: the build reuses the adapter and the AAC
checker, and the gaps above are the work.

## 2. Acceptance groups mapped to code

Paths are repository-relative. "Owner" is where the behavior must change.

| Group | Today (file and line read) | Change | Owner and files |
|---|---|---|---|
| **1 Profile and catalog** | The listing carries `product` and a `catalog` link (`ard.py:50-52`); the buyer checks the offer against the stand-in (`ard.py:115-141`, `_catalog_check`); the stand-in is `catalog.yaml` read by `cast.py:37-40` and served by `stage.py` (`CATALOG_ORIGIN`, `stage.py:52`); `sellers/*.yaml` name a catalog product; each seller's MCP app has `deal_put`, `deal_list`, `deal_get`, `ard_get`, `deal_withdraw`, `deal_allowance` only (`seller_mcp.py:233-264`) | The listing points to the seller's `/.well-known/ucp`; each seller serves `search_catalog`, `lookup_catalog`, `get_product`; the buyer's agent searches by product and shows the seller's price; the main run never reads `catalog.yaml` | existing: `ard.py`, `cast.py`, `stage.py`, `seller_mcp.py`, `buyer.py`, `desktop_server.py` (`ard_find_sellers`, `ard_show_listing`), `hosted/endpoint.py`, `hosted/server.py` (builds the public pages and routes, `server.py:145-180`), `cast.py` (reads `catalog.yaml` when it loads sellers, `cast.py:111,138`), `sellers/alder.yaml`, `sellers/kestrel.yaml`; new: `ucp_profile.py`, `ucp_catalog.py`, Maya's fixed UCP profile file served over HTTPS (Sherlock's plan) |
| **2 UCP checkout** | Order placed by `deal_put`/`deal_get` file swaps; payment by `pay.py` rails (`LightningRail`, simulated), approval is the `Question("Approve this payment", ...)` at `buyer.py:558` | `create_checkout`/`update_checkout`/`complete_checkout` on the seller; the buyer compares UCP total, the signed agreement and her approval; the completed checkout carries `org.agentactioncapsule.shopping.evidence_link` | existing: `seller_mcp.py`, `buyer.py`, `flow.py`, `desktop_server.py` (`ard_pay`, line 1455); new: `ucp_checkout.py`, `ucp_pay.py` (simulated UCP payment handler, labelled) |
| **3 AP2** | No mandates | Both mandates signed only after her approval; the deal record points to the exact checkout mandate; changed total, deal id or missing mandate stop the purchase | new: `ap2_signer.py`, `ap2_check.py` (real mandate signing and verification, section 3.4); existing: `buyer.py`, `desktop_server.py` (`ard_pay`); a capsule-evidence issue for the adapter's unchecked signature (section 1) |
| **4 Delivery and dispute** | Delivery through the seller's signed record (`flow.py:812` `delivery_record`, `buyer.py:747` `take_delivery`); disputes `adjudicator.py`, `buyer.py:916`; hosted sellers refuse (`hosted/endpoint.py:161`) | `get_order` shows delivery and the `order` member links our record; the buyer checks the record's digest and the seller's key and reports a swapped record as not matching; the 150-of-200 dispute is unchanged | existing: `seller_mcp.py`, `buyer.py`, `flow.py`; new: `ucp_order.py`; `adjudicator.py` untouched |
| **5 Negotiated price** | Counter-offers are scenario B: pending `offer_terms.py`, `buyer_b.py`, `seller_b.py`, `authorize.py`, `scenario_b/` (#1920) | The agreed counter-offer becomes the checkout total; any other total is refused (decision 3.1) | pending base; touches `buyer_b.py`, `seller_b.py`, `ucp_checkout.py` |
| **6 Witness and checkpoints** | The cadence is 1 minute (`party.py:64-67`); but `party.py` stamps on demand (`party.py:394-402`, `tick --now`), the deal tool stamps the agreement at once when it holds no stamp proof of its own agreement yet (`deal/open.go:471-476`), and `desktop_server.py:1587` and `receipt.py:61` take a stamp before a report; the on-demand message says the witness sees the minute (`deal_cadence.go:27-29`) | Stamps only on the schedule: remove or defer every on-demand stamp in the main run, including the ruling's (`capsulectl/internal/deal/deal_v1_ruling.go:481-495` stamps at once); the agent says it is waiting for the next checkpoint (`flow.py:81` waits 12 s, shorter than the 1-minute cadence); a test compares stamp times with the schedule | **shared Go code**: `deal/open.go`, `capsulectl/internal/deal/deal_cadence.go`, `deal_v1_agree.go`, `deal_v1_ruling.go`; demo: `party.py`, `flow.py`, `desktop_server.py`, `receipt.py`, `seed.py:169`, `adjudicator.py:413`, `witness_check.py:129` (a test-stamp probe, kept off the main run), `RUNBOOK.md` |
| **7 Two witnesses and a countersign** | One witness per profile (`deal.go:1282`); `ard_countersign` exists (`desktop_server.py:1609`), `countersigner.py` | A second stamp from an outside witness, one countersignature, both reached through the record's proof link (`record-proofs/1`, AAC §13) and verified by the buyer's agent; the buyer keeps copies | **upstream, not in this repository**: a proof-file builder and reader for AAC §13 (capsule-evidence), a witness list in the profile config (capsule-evidence `cli/profile.go`); **shared Go code**: `capsulectl/internal/deal`; demo: `party.py`, `countersigner.py`, `screens.py`, `receipt.py`. AAC §13.3 reuses the interop-profile-v2 §11.1.4 acknowledgment receipt, not the existing bundle countersign, so `ard_countersign` cannot be reused as is |
| **8 Seller check and evidence request** | History card read from a shared bundle and checked against her rules (`flow.py:117-143`, `limits.py`); the evidence request exists for the adjudicator (`adjudicator.py:100`) | The seller's `history_card` link in its UCP profile (AAC §14) is how she finds the card; one run where her rules need more and the buyer sends the seller an evidence request first; refusal or silence stops the purchase with a reason | buyer side: `buyer.py`, `limits.py`, `flow.py`, `desktop_server.py`, `ard.py`; seller side (receive, answer, refuse, time out: AAC §14 requires the answer from the responder the profile authorises, with request, subject and anchor checked): `seller_mcp.py`, `hosted/endpoint.py`, `adjudicator.py`'s request form reused; new: `ucp_profile.py` (card link) |
| **Whole build** | Sherlock's plan: the merchant deal record and the signed agreement are two records of one deal and must count once on the History card | One purchase appears once on the History card; the runbook's main path uses no deprecated piece; the demo says the sellers are demo sellers and the payment is simulated; names follow AAC PR 1001 | `flow.py`, `screens.py`, `RUNBOOK.md`, `README.md`, `reset.py`, `seed.py` |

Group 6 also says regular stamps must continue with no stop after 2 idle hours. The stop is in
the demo: `flow.py:90` (`ROUTINE_TICKS_S = 2 * 3600`), read by the seller loop (`flow.py:329-338`,
`routine_ticks`) and by Maya's cadence poll (`desktop_server.py:641-644`). PR 6 removes it from the
main run and the runbook says to close the demo when finished.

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
- The deal id already exists at the offer stage (`party.py:466-468`, `offer` returns `deal_id`), so
  the seller reuses it and maps the code to it, rather than minting a second id. The code is bound
  to the buyer's key, the product, the agreed amount and one checkout. The code travels inside the
  signed counter-offer and agreement (`deal_put`, `deal_get`), so a signed record covers it, and
  the buyer checks that the response's deal id equals the agreement's (acceptance 3, box 3). A retry of
  the same `create_checkout` returns the same checkout, and a second checkout with the code is refused.
  AAC §4 (lines 250-267) needs the key to be stable across the UCP messages and the records.
- UCP's discount extension has code submission and rejected codes with error codes
  (`docs/specification/shopping/extensions/discount.md`, release `v2026-08-25`). It does not state
  single-use limits, so the single-use rule is the demo seller's own policy and is tested by the
  second-use refusal.

If the negotiated-price PR (3b) finds the discount extension cannot carry a code bound to one deal,
it proposes a new extension version, which Steven has accepted as an option (section 6). Only group 5 depends on the answer: the
listed-price checkout (PR 3), AP2 (PR 4) and everything after it proceed without it.

### 3.2 HTTPS for local sellers

**Choice: every UCP endpoint is HTTPS, local ones included.** Hosted sellers already serve TLS
through the Cloud Run mapping (`hosted/DESIGN.md:26`). Local sellers serve HTTPS on localhost with
a self-signed certificate that only the demo's own processes trust through `SSL_CERT_FILE`, the
same way `countersigner.py:12-21` already does for its HTTPS service; nothing is added to the
person's system trust store. Maya's UCP profile is a fixed file served over HTTPS from the hosted
side (Sherlock's plan, open point "Maya's agent needs a UCP profile").

Why: the AAC extension schema requires `https://` for `terms.uri` and `document_uri`
(`ucp-extension-v1.json:70-78`), and a local self-signed certificate has a precedent in this
directory and needs no root install.

**Two runs, two claims.** AAC §6's fetch rule also forbids special-use addresses, with the resolved
address checked (`docs/interop/ucp-extension.md:392-398`), so a reader following it rejects a
localhost seller. Only the fetch rules are therefore claimed on the hosted sellers over public HTTPS; the schema
validator pass of acceptance 2 needs no public address and runs in both runs. The all-on-one-Mac run is a
labelled local exception: its buyer allows loopback only when the run says so, and the screen says
"local demo seller". The hand run covers both.

### 3.3 Disputes on hosted sellers

**Choice: keep disputes local-only in this build.** The 150-of-200 dispute (acceptance 4) runs in
the local run, where `adjudicator.py` already ends it in a ruling. The hosted refusal
(`hosted/endpoint.py:161`) stays, with its line updated to name the local run.

Why: `hosted/DESIGN.md:148` left a hosted adjudicator out of the hosted sellers' design (it names
"#526-p2"), Sherlock's plan lists disputes as unchanged records, the box says the dispute "still" ends in a ruling, and no group
2 to 8 box needs a hosted dispute.

### 3.4 The ECDSA mandate signer

**Choice: a separate ES256 (P-256) key per buyer profile, held in a new `ap2_signer.py`, that signs
a mandate only inside the approval handler after Maya's own yes, bound to that checkout.** It is not
an MCP tool, so the agent cannot call it, and it is separate from the Ed25519 deal keys; only its
public key goes in the profile's key set.

- **Approval must be a person's.** `desktop_server.py:556-563` lets `ARD_APPROVAL=none` answer every
  dialog yes on the simulated rail, and `ard_pay` uses it (`desktop_server.py:1478-1483`). The
  signer refuses when the approval came from that gate, so a run with the dialog off cannot produce
  a mandate; tests that need a mandate use a test fixture key, not the main run's signer path.
- **The approval names the checkout.** The signer takes the checkout id, total and deal id the
  dialog showed and signs only a mandate that embeds the same checkout (AAC §4 rule 4).
- **Real verification is new work.** The adapter does not verify the mandate (section 1), and AAC
  §12 used synthetic JWS (lines 656-659), so PR 4 first reads the AP2 specification's mandate
  structure (`docs/specification` in the AP2 repository; this note did not read it) and writes
  `ap2_signer.py` and `ap2_check.py` to it. Roles follow the pinned UCP
  AP2 extension (`ap2-mandates.md` at `87dd4b1f`, lines 411-452): the merchant verifies the checkout
  mandate against its own signed checkout, and the payment handler verifies the payment mandate and
  its binding to that signed checkout, so the demo's `ucp_pay.py` (the simulated handler) owns the
  second check, and the buyer verifies the merchant's `merchant_authorization` before presenting
  the checkout for consent.
- A capsule-evidence issue asks the adapter to verify the mandate signature, so the demo's check can
  later become the shared one.

Why: AP2 v0.2 needs ECDSA, and the pinned extension allows `ES256`, `ES384` and `ES512`
(`ap2-mandates.md:135` at `87dd4b1f`); PR 4's reading of the AP2 specification may change the curve
or algorithm. The deal keys cannot sign it, and the cheapest guarantee for
"the agent cannot sign without approval" is that no tool reaches the key.

### 3.5 The composition capsule check

**Choice: a check-only PR after group 4. If it passes, the buyer's agent makes one composition
capsule per completed deal; if not, the build ships without it** (Sherlock's plan: the demo works
without it).

The rule to check is in
[draft-mih-sato-agent-accountability-composition-02](https://www.ietf.org/archive/id/draft-mih-sato-agent-accountability-composition-02.txt),
section 4 (lines 408-490) and the WHAT slot rule (lines 1546-1553): slots compose through a shared
subject digest or through a cryptographically protected cross-reference that names both profiles and
binds both digest values, and a WHAT record that cites an adjacent slot's record must sign the
adjacent profile's label, the cited record's identifier and a digest of its exact bytes. UCP and AP2
objects carry no shared action digest, so the join is the cross-reference. The check: the deal record
(AAC §6) already commits to the AP2 checkout mandate and the completed checkout; test that its signed
payload covers label, identifier and exact-bytes digest for each, on a completed purchase from the
run. The slot mapping is provisional: the draft's AUDIT slot asks for evidence of runtime enforcement,
which a witness stamp or ruling alone may not give, so the check reports each slot as met, partly met
or open. If it passes, PR 10b (filed only then) makes the buyer's agent produce the capsule, because
it alone holds Maya's approval record (WHO), the mandate (CAN) and the deal record (WHAT).

### 3.6 The second witness

Steven's ruling
([comment](https://github.com/action-state-group/evidencebook/issues/2011#issuecomment-7784370168)):
use Laurent Lemonnier's or Fabio Ramos's transparency service; if neither is ready, send a PR into
one and run one witness for now.

What I found:

- **Laurent Lemonnier**: `Laurent-Lemonnier/dps-scitt-decision-layer` documents `ts.isoluce.net`, a
  SCITT transparency service. It takes COSE Signed Statements and returns RFC 9162 receipts, and
  its registration policy refuses a statement whose issuer key is not a configured trust anchor
  (`interop/registration-vectors/README.md`, vectors R10 and R11). Its
  `READERS-AND-WITNESSES.md` describes the procedure to be listed as a witness or second log; it is
  not evidence that the service takes our checkpoints. Its policy evaluation does not test receipt
  issuance (the vectors README says so). Our witness, `witness.agentactioncapsule.org`, is listed
  there as another log holding the one-chain records.
- **Fabio Ramos (Infoblox)**: an Infoblox engineer in a live partnership track that Steven and Ethan
  own (the PM agent's memory, 2026-12-14). I found no public repository or service of his that
  takes checkpoints, which is "not found", not "does not exist". This build does not contact him;
  that track is Steven's and Ethan's.

**Choice: ts.isoluce.net first, with the ruling's fallback of one witness until it lands.** Two gaps
are real. First, the PM agent's memory of a 2026-11-30 probe says ts.isoluce.net is a SCRAPI-11
`POST /entries` log described as a "demonstration log; no witness, no gossip", and that only our
witness takes `/checkpoints`; so our client needs a SCRAPI transport and a continuity policy, and a
receipt from a log with no continuity checking may not show "this record existed by this time" the
way a witness does (acceptance 6 and 7). That memory dates from 2026-11-30, so W1 re-probes before
anything is called ready. Second, the format gap: the AAC proof file wants, per stamp, a checkpoint, an inclusion proof of the
record's `capsule_id` and receipts (AAC §13.1), while our tick leaves are salted per-log
checkpoints (section 1). So:

1. PR W1 (spike, no demo change): follow AAC §13 (lines 735-739, 782-788, 796-805): submit only
   the checkpoint digest of a test record's log to a test instance of the service as a Signed
   Statement under the issuer key we would use, then verify the receipt against that digest with a
   verifier written from RFC 9162, including the protected-header restrictions. Success is a stamp
   AAC §13.2 accepts, plus a written statement of what the service guarantees about checkpoint
   continuity, not only a registered statement. AAC's `schemas/generate_ucp_extension_examples.py`
   (`stamp`, `countersign`, `proof_file`, lines 288-300) and its checker are the reference to start
   from. The result decides W2.
2. PR W2 (always filed; W1 decides what it changes): the actual code PR that makes the service's
   receipts verify as stamps. If W1 shows our side lacks an adapter, W2 is ours: a SCRAPI transport
   and a continuity policy in our client. If W1 shows the
   service cannot produce a compatible receipt, W2 is the PR into Laurent's repository the ruling
   asks for. An issue to him is not a substitute.
3. Until W2 lands the demo runs one witness and everything else in group 7 ships (PR 7a: the
   countersign, the proof link with one stamp, the buyer's copies, the screens); only the
   two-witness boxes wait for PR 7b, the second-witness activation.

Neither screen calls a witness independent while Action State runs it.

## 4. PR split

Start: PRs 1920 and 2017 merge. Each PR below is filed as a sub-issue of #2011 and re-reads its
pending paths on the merged main.

Two kinds of regression check repeat in every PR that reaches the demo: the screen says the sellers
are demo sellers and the payment is simulated (accountable PR: 2 for the seller label, 3 for the
payment label, which later PRs may not remove), and the Lightning run still passes (section 5).
Hand runs are in Goose Desktop only.

| # | PR | Files | Acceptance boxes | Hand-run steps | Depends on |
|---|---|---|---|---|---|
| 0 | Move to the neutral names | the `go.mod` pins (`go.mod`, `capsulectl/go.mod`) that pick up the capsule-evidence reader; no schema copy, the demo reads AAC's published `ucp-extension-v1.json` | Whole build: names from AAC PR 1001 | none | [capsule-evidence#940](https://github.com/action-state-group/capsule-evidence/issues/940) |
| 1 | Dollars, a new default rail and the frozen msat run kept | `seed.py`, `limits.py`, `flow.py`, `pay.py`, `party.py` (`CURRENCY` at `:84`, the offer amounts at `:455-459,514`), `buyer.py` (the msat decision input at `:266-283`), `desktop_server.py` (the limit and assessment tools, `:1018-1053,1217-1228,1303`), the rail choice in `demo.py:39` and `goose/open-windows.py:779` (a new `ucp` default beside `fake`, `lightning`, `local`), and the two guards that refuse a hosted run unless the rail is `fake` (`goose/open-windows.py:790-792`, `demo.py:310-312`, `wording.HOSTED_FAKE_RAIL_ONLY`), `sellers/*.yaml`, `screens.py` | none alone; sample deals and her limits in dollars so a dollar deal counts | fresh setup; find sellers; check limits in dollars; a hosted `ucp` launch starts | 0 |
| 2 | UCP profile and catalog | `ard.py`, `cast.py`, `stage.py`, `seller_mcp.py`, `hosted/endpoint.py`, `hosted/server.py`, `buyer.py`, `desktop_server.py`, `sellers/*.yaml`, new `ucp_profile.py`, `ucp_catalog.py`, Maya's profile file | Group 1 (both boxes), group 8 box 1; a same-price different-product test for group 1; demo-seller label | find a product she was not told about; read the price; confirm `catalog.yaml` was not read | 1 |
| 3 | UCP checkout at the listed price | `seller_mcp.py`, `buyer.py`, `flow.py`, new `ucp_checkout.py`, `ucp_pay.py` (the simulated handler), new `ucp_validate.py` and its test (runs UCP's own checkout schema from release `v2026-08-25` over the completed checkout with our member; not run anywhere in this repository today) | Group 2 (both boxes); simulated-payment label | order at the listed price; change each of total, agreement, approval | 2 |
| 3b | Negotiated price | `buyer_b.py`, `seller_b.py`, `seller_mcp.py`, `ucp_checkout.py` | Group 5 | order at a counter-offered price; use the code twice; any other total is refused | 3, #1920, section 3.1 |
| 4 | AP2 mandates | new `ap2_signer.py`, `ap2_check.py`; `ucp_pay.py` (payment mandate check); `buyer.py`, `desktop_server.py`, `seller_mcp.py`; a capsule-evidence issue for the adapter | Group 3 (all three) | approve and complete; deny; run with the dialog off and see the signer refuse; tamper total, deal id, drop a mandate | 3 |
| 5 | Delivery, `get_order` and dispute | `seller_mcp.py`, `buyer.py`, `flow.py`, new `ucp_order.py`, `hosted/endpoint.py` (refusal line); produces the order record and the proof link PR 7 uses; the one-purchase-once count lives in the History card derivation (`capsulectl/internal/deal`, the `standard_history` code, and `flow.py`'s card view): PR 5's first step locates where the merchant deal record and the signed agreement are counted and fixes it there | Group 4 (both boxes); Whole build: one purchase once on the History card | deliver, read `get_order`, swap a record, run the 150-of-200 dispute to a ruling | 4 |
| 6 | Stamps on the schedule only | `deal/open.go`, `capsulectl/internal/deal/deal_cadence.go`, `deal_v1_agree.go`, `deal_v1_ruling.go`; demo `party.py`, `flow.py`, `desktop_server.py`, `receipt.py`, `seed.py`, `adjudicator.py`, `RUNBOOK.md`; setup stamps (`setup.sh:667-677`, `hosted/server.py:258-269`) are named and excluded; `screens.py` and `receipt.py` carry the line that says what a witness stamp proves ("this record existed by this time"; the witness is on by default today, `deal.go:1282`, so box 1 changes wording only) | Group 6 (all five): the guarantee covers a purchase's steps from the first deal step onward, not setup or hosted seeding, and the timing test checks that boundary | run a purchase with a clock reading the stamp times; the agent's wait message; leave the demo open past 2 hours | none (can run beside 2 to 5) |
| 7a | Countersign, proof link and copies (one witness) | upstream: the proof-file builder and reader (capsule-evidence); demo `party.py`, `countersigner.py`, `screens.py`, `receipt.py` | Group 7 boxes 3 to 5 and the proof-link part of box 1 | one purchase with one stamp and the countersign through the proof link; the owner's opt-in; delete the seller's copy and still dispute | 5, 6, the upstream proof-file issue |
| 7b | Second witness activation | a witness list in the profile config (capsule-evidence `cli/profile.go`), `capsulectl/internal/deal`, `party.py`, `screens.py` | Group 7 boxes 1 and 2 | one purchase with both stamps; take one witness down | 7a, W2 |
| 8 | Evidence request before buying (scenario below) | buyer side `buyer.py`, `limits.py`, `flow.py`, `screens.py`, `desktop_server.py`; seller side `seller_mcp.py`, `hosted/endpoint.py` | Group 8 boxes 2 to 4 | normal run sends none; the strict-rules run sends one and goes on; refusal and silence each stop the purchase with a reason | 2 |
| 9 | Runbook, deprecations and labels | `RUNBOOK.md`, `README.md`, `reset.py`, `catalog.yaml`, `stage.py` | Whole build: the runbook's main path uses no deprecated piece; Lightning run passes | the whole RUNBOOK from a fresh setup, and the Lightning run | 2, 3, 3b, 4, 5, 6, 7a, 8 (not 7b: until it lands the runbook says one witness, as Steven ruled; group 7 boxes 1 and 2 then stay open by design, not as a failure) |
| 10 | Composition check (check only) | a test and a short doc | none; Sherlock's plan, "composition capsule" | none | 5, section 3.5 |
| 10b | Composition capsule maker, filed only if PR 10 passes | `buyer.py`, `receipt.py` | none; Sherlock's plan | one purchase ends with one capsule | 10 |
| W1 | Witness spike | none in the demo | prerequisite of group 7 | one test statement and receipt | none |
| W2 | Witness adapter (the PR into the service, or our side) | decided by W1 | prerequisite of group 7's two-witness boxes | the receipt verifies as a stamp | W1 |

**PR 8's scenario.** A stranger can ask a seller only for `history_card/2`, within a budget of 3
other asks per week (`packs/ard-demo-disclosure/pack-source.yaml`, tier `stranger`; both sellers
declare `subjects: [checkpoints]`, `derivations: [history_card/2]`), so no disclosure-pack change is
needed and the deal-half stays for counterparties. In the normal run the card in the seller's
published bundle (`flow.py:117-143`) satisfies her rules and no request is sent. In the strict run her
limits add a checkpoint-recency rule: the card's newest checkpoint must be no older than a stated age
(the assessment input carries it as `latest_checkpoint_at`, `buyer.py:265`). It says nothing about
the card's deal statistics, which `history_card/2` does not carry (it is a sampled checkpoint chain
with no deal counts, `capsulectl/internal/deal/deal_standard_history_staple.go:35-42`); those stay
what the buyer's `standard_history/5` check already reads. The bundle card is older than the cutoff,
so her agent sends the seller an evidence request for `history_card/2` whose
`coverage.min_freshness` is the absolute cutoff time `now - age` (the field takes a time or a
checkpoint size, not an age; wire form of `adjudicator.py:99-103` with a card subject in place of a
deal correlation) and checks the returned card's newest checkpoint against that cutoff itself. The
seller answers a fresh card or refuses; her rules run again on the answer (`refs.answers`,
`buyer.py:280`), which today is empty. Silence or refusal stops the purchase with a reason. PR 8's
first step checks that the Everyday Rules pack has a checkpoint-recency finding and, if not, adds
the limit as a demo limit in `limits.py`.

Files outside `examples/ard/`: PR 0 (pins), PR 5 (the History-card count may land in
`capsulectl/internal/deal`, once its first step locates it), PR 6, PR 7b and the upstream issues. The
demo PRs 1 to 4, 8 and 9 stay inside `examples/ard/`.

## 5. The Lightning run: frozen pieces

The Lightning run keeps the old pieces it needs, gets no new features, and is labelled the older
version (#2011). Frozen, and not edited by PRs 1 to 9 beyond what a shared signature forces:

- `catalog.yaml` and `ard.py`'s `_catalog_check` path (`ard.py:99-141`), the `/catalog/...` routes
  in `stage.py`, and the `catalog` feed role (`feeds.py:20`).
- msat prices, `LightningRail` and the `local` real-payment rail in `pay.py` (`pay.py:240-246`;
  `RUNBOOK.md:432` runs it with `--rail local`), and `limits.py`'s msat limits.
- The `deal_put` and `deal_get` order step as the ordering step, and the approval dialog as the
  only proof of payment approval.
- The run's runbook section stays, relabelled.

A run with `--rail lightning` or `--rail local` takes the frozen paths; the main run takes the
dollar and UCP paths and its simulated payment is the UCP handler of PR 3, not `--rail fake`. PR 9
removes a frozen piece only once nothing uses it.

## 6. Steven's answers

Both questions this note raised were answered by Steven ([recorded on #2011](https://github.com/action-state-group/evidencebook/issues/2011#issuecomment-7788630506)):

1. **Second witness.** "if not yet just have one": the build runs one witness until a second
   service takes our checkpoints (W1 and W2 in section 4). Fabio Ramos's service stays unconfirmed;
   it replaces ts.isoluce.net only if it exists and takes our checkpoints.
2. **Extension version.** "yes acceptable as we should support the whole of ucp": if the discount
   code cannot carry the agreed deal (3.1), a new AAC extension version is acceptable. PR 3b then
   proposes it in agent-action-capsule, which still needs that repository's own spec gate.
