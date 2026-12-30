# Running the ACP purchase on the ARD demo

Maya's agent finds a demo seller through ARD (the demo's seller directory), reads its catalog, opens an ACP checkout session with the seller (ACP is the Agentic Commerce Protocol, the checkout protocol of OpenAI and Stripe) that carries our evidence link, shows Maya what the session says, completes it only after she approves, and checks the order and the signed record it links. **The sellers are demo sellers and the payment is simulated: no money moves.** Every ACP search result, question and order line Maya's window prints ends with that sentence; the `REFUSED` line for a question you did not approve does not, because nothing was ordered, and some other refusals may not either.

This is the ACP run beside the UCP one ([RUNBOOK-UCP.md](RUNBOOK-UCP.md)), on the same four Goose windows and the same sellers; the UCP run is unchanged. It uses the ACP extension of agent-action-capsule (`docs/interop/acp-extension.md`, "the note"), which links a purchase to the evidence records each side keeps about it. Do [RUNBOOK.md](RUNBOOK.md) steps 1 to 8 as written (set up, set the paths, quit Goose and reset, make the sample history, start the countersigner, open the four windows with no `--rail`, click Trust and Execute in every window, check each window's extensions), then come back here. It needs no other set-up and no real rail. The lines below are what the demo is expected to print. Each says what to type and what to expect.

**The dollar run.** As for UCP: type the commands of RUNBOOK.md steps 4 and 6 as written, with no `--rail`; the prices are US dollars.

## What this demo shows of the extension, and what it does not (the demo form)

This is a demo form of the evidence link, so no one should read the run as conformant. The ACP session, the evidence profile and the discovery document carry the extension as the note's sections 3 to 5 define them (the declaration `org.agentactioncapsule.evidence_link@2026-12-22` and its four `extends` paths, the `evidence_link` member with the profile, the deal id and the terms, the buyer card echo, the profile and its record keys, the discovery document that names the extension and nothing of the seller), with these exceptions, all of which the UCP run has too (see "See the UCP payloads" in [RUNBOOK-UCP.md](RUNBOOK-UCP.md)):

1. **Addresses.** A demo seller serves over HTTP on this computer, and Maya's card pointer uses the demo's own `urn:ard:` address, where the extension's schema asks for `https://`. The tests check every payload against the extension's schema with only those two kinds of address rewritten.
2. **The terms are not a capsule.** The session's `terms` and the profile's `sealed_terms` point at the seller's signed commitment as it is served (the `digest` is the SHA-256 of those octets), not at an Agent Action Capsule sealing the terms. Nothing in this repository writes such a capsule yet (https://github.com/action-state-group/actionstate/issues/2175, the maker of the `commerce.deal` and `commerce.order_entry` capsules).
3. **The record is the demo's.** The seller's record of the order is a `demo-order-record` (under UCP it is now a set of Agent Action Capsules), signed (EdDSA) by the key its evidence profile lists, not an Agent Action Capsule. There are no proof files, and no order events: real ACP sends the buyer an order event for each change (shipped, delivered, returned), and the note joins each to the deal; this demo sends none (they wait on #2175).
4. **The seller does not read Maya's card.** Maya's card pointer carries the demo's `urn:ard:` address, which the seller cannot fetch, so its session echoes the pointer when the profile lists its form and the record holds the card digest the pointer carries. The note (section 5) has a merchant echo a card only when it has read it, and treat the buyer as having sent none until it knows the responder is the buyer: the demo seller does neither, and the UCP run is the same.
5. **No mandate.** This ACP demo carries no signature over what Maya approved. In the UCP demo, mandates signed by her agent's key, not by Maya, carry it; here there are none, and after the purchase Maya's window says so (A4).

The five `acp_*_checkout_session` MCP tools stand in for ACP's REST calls (the discovery document says `mcp` and its `api_base_url` is the seller's endpoint); ACP's request item has no quantity, so 2 badges are the item listed twice. It also differs from the UCP run in these ways, all from the note: a History card that Maya's agent cannot build or read does not stop the purchase (it is not offered, and the record then names no card digest); the terms the seller's session names are shown to Maya before she answers (the UCP run asks first and reads the terms after); the evidence profile is read again from the same address when the record is read, so a key the seller has since removed leaves the record unattributed (the line says so) instead of failing the purchase.

## The steps

**To see a step's JSON:** open a separate terminal window (not a Goose window), paste the `export` line of [RUNBOOK.md](RUNBOOK.md) step 2 into it, and `cd ~/ard-demo/evidencebook-skills/examples/ard`. After each step, paste only the command from its "See this step's JSON" line (the part that starts `../../.venv/bin/python`) into that terminal and press Return.

### A1. Maya's window: find a seller through ARD

```
Find sellers of conference badges.
```

**Expect:** the same as UCP step U1 (Maya's ARD find tool finds the demo sellers). If it finds only one seller, wait until both seller windows are open and ask again ([RUNBOOK.md Troubleshooting 4](RUNBOOK.md#troubleshooting)).

### A2. Maya's window: read the sellers' ACP catalogs

```
Find conference badges in the sellers' ACP checkout catalogs.
```

**Expect:** two lines, cheapest first, each seller's own USD price, then the demo sentence:

```
1. Kestrelwick Badge Works: 200 conference badges, delivered by Friday (product badges-200), $200.00 each
2. Aldermoss Badge Works: 200 conference badges, delivered by Friday (product badges-200), $240.00 each
These are demo sellers, and the payment is simulated: no money moves.
```

A seller is listed only if its ACP discovery document names the extension and its window is open (A6). ACP has no catalog search of its own (it carries the checkout, and sellers publish products in a feed); the demo reads the catalog tools the seller's endpoint also serves, as the stand-in for that feed. A later search replaces the earlier one: buy from the last search's list.

**See this step's JSON:** `../../.venv/bin/python -m acp.show steps A2` (each seller's ACP discovery document, then its catalog search, as Maya's agent sent and received them).

### A3. Maya's window: ask to buy, and say no

```
Buy 2 from Kestrelwick Badge Works through ACP checkout.
```

**Expect:** a question in Maya's chat (or a form, see RUNBOOK.md "Before you type"). Behind it Maya's agent has already opened the session (nothing is ordered by that) and checked what the seller answered: the question shows the seller's signed terms it checked and the session's links.

```
Approve this purchase
Buy 2 x 200 conference badges, delivered by Friday from Kestrelwick Badge Works for $400.00? Its signed terms (SHA-256 <the first 12 characters of the digest>...) say: Kestrelwick Badge Works (signing key <the first 12 characters of the key>...), whose signature checks out, answers evidence requests about <the subjects and derivations it answers> within <its answer time>; <whether a person approves its answers> (links: http://127.0.0.1:<port>/commitments/kestrel.json). These are demo sellers, and the payment is simulated: no money moves.

To answer Buy, type exactly: Buy
To decline, type exactly: Cancel
Any other reply is shown back to you and the question stays open. If you don't answer by <time ten minutes from now, for example 10:42 PM CST>, nothing will be paid.
```

(The seller's terms file is its signed `evidence-commitment/1`, long because it carries a checkpoint and a History card; the question shows the members a person can read, after Maya's agent has checked the signature against the key the file names. A file that does not verify ends the purchase before this question.) Answer No: type `Cancel` (a form that times out, after 5 minutes, also ends this way):

```
REFUSED: Not approved, so the session was not completed and nothing was ordered.
```

Nothing was ordered. The session the agent opened stays open at the seller and is never completed.

### A4. Maya's window: buy

Ask again (`Buy 2 from Kestrelwick Badge Works through ACP checkout.`), then type exactly `Buy`.

**Expect:**

```
Ordered 2 x 200 conference badges, delivered by Friday from Kestrelwick Badge Works for $400.00 (order ord_acp_...).
The session and the order carry our evidence link (deal deal-...), and the signed record it links matches this purchase. The seller's signing key is in its evidence profile. The seller's endpoint keeps that record at /records/deal-....json, readable only with your key; the seller's window tells its owner that the order was placed. You approved this purchase here. ACP carries no signed approval, so the record does not show one. These are demo sellers, and the payment is simulated: no money moves.
```

"Matches this purchase" means Maya's agent compared the completed session with the one she approved (the same profile, deal and terms, the order naming this session and deal), then read the seller's signed record and compared what was bought, the total, the deal and the digest of the terms. "The seller's signing key is in its evidence profile" means the record's signature verifies under a key that the profile, read again from the address the session named, lists. If the profile cannot be read then, or no longer lists the key, the line says instead `The record could not be tied to the seller (...)`: the purchase stands and the record is not called the seller's. If the record does not match, the line says so and names what differs.

If Maya's History card has not been built yet, the purchase goes on all the same: the record then names no card.

**See this step's JSON:** `../../.venv/bin/python -m acp.show steps A4` (the session created, the card offered, the session completed and read, with the seller's pages Maya's agent read through its endpoint: the evidence profile and the record).

### See the ACP payloads (after A4, in a terminal)

The evidence link here is a demo form, as the section above says. For an audience that wants the JSON: these commands print the payloads the seller's endpoint serves, read only (signed reads under Maya's deal key; they order nothing and change nothing). Run them in the terminal set up as at the top of this runbook, from the demo's `examples/ard` with its Python:

```
# first paste the `export` line of RUNBOOK.md step 2; without it these commands end in a Python error
cd ~/ard-demo/evidencebook-skills/examples/ard
../../.venv/bin/python -m acp.show discovery kestrel                # the ACP discovery document
../../.venv/bin/python -m acp.show profile kestrel                  # the evidence profile the last session named
../../.venv/bin/python -m acp.show session kestrel deal-<id>        # the checkout session, with its order
../../.venv/bin/python -m acp.show record kestrel deal-<id>         # the seller's signed order record
```

`<id>` is the 12 characters after `deal-` in Maya's A4 reply. `alder` works in place of `kestrel`. Strings over 80 characters are cut as in the UCP runbook; add `--full` to `steps` to print everything.

**Point at:**

- `discovery`: the extension by name, `spec` and `schema` only. No keys, no profile link, nothing that names the seller (the note keeps these out of ACP's discovery document).
- `profile`: `type` `evidence-profile/1`, `keys` (the seller's public record key, an Ed25519 key), `config` (`record_kids`, `card_forms`, `sealed_terms`). Its address has a 128-bit random token, so it cannot be guessed or listed: only a session names it.
- `session`: `capabilities.extensions` (the declaration with its four `extends` paths), `evidence_link` (`profile`, `deal_id`, `terms`, and `buyer_card` when Maya's card was offered), and `order`, whose own `evidence_link` holds the deal id only.
- `record`: the seller-signed order record (`type` `demo-order-record`): the deal, order, session (`checkout_id`), total and `terms_digest` match the session's, `signature` is the seller's detached EdDSA signature over it (its `kid` is one of the profile's `record_kids`).

### A5. The seller side

The order and its signed record live in the seller's endpoint. Kestrelwick's own window tells its owner that the order was placed, once per order, when the seller's agent is asked. Type this into Kestrelwick's window:

```
Call ard_seller_watch.
```

The seller's skill tells its agent not to say a tool's lines again, so the line is in the tool's block in the chat: click the `ard_seller_watch` block to open it.

**Expect:** the tool prints what your shop did since the window's first reply (waiting up to 50 seconds if there is nothing new), and among it this line for the order:

```
Order placed through your ACP checkout: 2 x 200 conference badges, delivered by Friday, $400.00 in all, order ord_acp_.... It carries the buyer's evidence link (deal deal-...). The payment is simulated: no money moved. Your shop marked the order delivered; the delivery is simulated too, so nothing was shipped. Your History card does not count this order: there is no agreement signed by both sides.
```

It says "placed", not paid; the delivery is simulated. This is the UCP line with "ACP checkout" in place of "UCP catalog".

### A5b. Maya's window: ask about the order

After A5 (the seller's window has marked the order delivered), ask Maya's agent:

```
Has my Kestrelwick Badge Works order been delivered? (the ACP one)
```

**Expect:** her agent reads the order again and says:

```
Kestrelwick Badge Works marked order ord_acp_... as delivered. The delivery is simulated: nothing was shipped. The session and the signed record it links still match this purchase (deal deal-...). These are demo sellers, and the payment is simulated: no money moves.
```

**Where the order status comes from.** ACP has no API for reading an order (its order management is out of scope), and a real seller tells the buyer by sending order events. This demo sends none; Maya's agent re-reads the checkout session, whose `order` the demo seller updates when it delivers (a demo-only read), and the signed record. Asked before A5, the same question answers `Kestrelwick Badge Works has not marked order ord_acp_... as delivered yet.` When the seller cannot be reached (A6) it answers `could not be checked just now (...)`, never that the order does not match. `../../.venv/bin/python -m acp.show session kestrel deal-<id>` prints the session: after the delivery its `order` holds `fulfillments` with one `delivered` event (simulated).

### A6. A seller whose window is closed

Close Kestrelwick's Goose window (its close button), then in Maya's window:

```
Find conference badges in the sellers' ACP checkout catalogs.
```

**Expect:** Kestrelwick is left out, Aldermoss is listed:

```
Kestrelwick Badge Works: the seller's window is not running, so it is left out. These are demo sellers, and the payment is simulated: no money moves.
```

Then `Buy 2 from Kestrelwick Badge Works through ACP checkout.` is refused and nothing is ordered (`REFUSED: Kestrelwick Badge Works's window is not running, so nothing new was ordered. Start it, search again, then order. ...`). To reopen the window, print its link and open it as in RUNBOOK-UCP.md U6.

### A7. Shut down and reset

As in RUNBOOK.md "Shut down and reset": quit Goose and run `demo.py reset --end-of-run`, then check nothing of the demo is left running.

## What this does not show

- A real payment, a real seller or real money: the payment handler is simulated and the sellers are the demo's.
- The buyer's signed approval: ACP has none, so the run shows what Maya's agent saw and that she approved here, not a signature that proves it.
- Agent Action Capsule records, proof files and order events for the purchase: they wait on https://github.com/action-state-group/actionstate/issues/2175, as the demo form above says.
- A second buyer, or a price the buyer and seller negotiate: the price is the catalog's.
