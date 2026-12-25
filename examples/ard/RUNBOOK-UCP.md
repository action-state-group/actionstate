# Running the UCP purchase on the ARD demo

Maya's agent finds a demo seller through ARD (the demo's seller directory), reads its UCP catalog (UCP is the shopping protocol the catalogs and checkout use), buys through a UCP checkout that carries our evidence link and a simplified form of an AP2 mandate, made for this demo (signed by Maya's agent with its own key after Maya says yes; it is not Maya's signature or a payment provider's proof), and checks the order and the signed record it links. **The sellers are demo sellers and the payment is simulated: no money moves.** Every UCP search result, question and order line Maya's window prints ends with that sentence; the `REFUSED` line for a question you did not approve does not, because nothing was ordered, and some other refusals may not either.

This runs on the same four Goose windows as [RUNBOOK.md](RUNBOOK.md). Do its steps 1 to 8 as written (set up, set the paths, quit Goose and reset, make the sample history, start the countersigner, open the four windows with no `--rail`, click Trust and Execute in every window, check each window's extensions), then come back here. It needs no other set-up and no real rail. The lines below are what the demo is expected to print; the hand runs are recorded in evidencebook#2011. Each says what to type and what to expect.

**The dollar run.** The main run is in US dollars (evidencebook#2027): type the commands of RUNBOOK.md steps 4 and 6 as written, with no `--rail`. Don't mix it with the older run in msat: with a history made by `--rail fake`, assessing the sellers says "Small orders only: this history supports deals under $1.00". With `--rail fake` throughout, the ARD listings are in msat and the UCP catalogs are in dollars.

## The steps

**To see a step's JSON** (the "See this step's JSON" lines below): open a separate terminal window (not a Goose window), paste the `export` line of [RUNBOOK.md](RUNBOOK.md) step 2 into it, and `cd ~/ard-demo/evidencebook-skills/examples/ard`. After each step, paste only the command from its "See this step's JSON" line (the part that starts `../../.venv/bin/python`) into that terminal and press Return.

### U1. Maya's window: find a seller through ARD

```
Find sellers of conference badges.
```

**Expect:** Maya's ARD find tool runs and finds the demo sellers (as in RUNBOOK.md Run 2). If it finds only one seller, wait until both seller windows are open and ask again ([RUNBOOK.md Troubleshooting 4](RUNBOOK.md#troubleshooting)); if a History card cannot be read, see "Before you type" in RUNBOOK.md.

**See this step's JSON:** `../../.venv/bin/python -m ucp.show steps U1` (the registry search, then each seller's own listing, its entry in the demo's catalog stand-in and its signed terms, as Maya's agent sent and received them. Prices here are in dollars (the JSON's `price_msat` fields carry cents on this run: 20000 is $200.00), or in msat with `--rail fake` (the older run); each seller's UCP catalog comes in U2; the setup is in "See the UCP payloads" below).

### U2. Maya's window: read the sellers' UCP catalogs

```
Find conference badges in the sellers' UCP catalogs.
```

**Expect:** two lines, cheapest first, each seller's own USD price, then the demo sentence:

```
1. Kestrelwick Badge Works: 200 conference badges, delivered by Friday (product badges-200), $200.00 each
2. Aldermoss Badge Works: 200 conference badges, delivered by Friday (product badges-200), $240.00 each
These are demo sellers, and the payment is simulated: no money moves.
```

A search lists only sellers whose window is open (U6). A later search replaces the earlier one: buy from the last search's list.

**See this step's JSON:** `../../.venv/bin/python -m ucp.show steps U2` (each seller's catalog search, request and response, and its UCP profile fetch the first time this window reads it; the setup is in "See the UCP payloads" below).

### U3. Maya's window: ask to buy, and say no

```
Buy 2 from Kestrelwick Badge Works's UCP catalog.
```

**Expect:** a question in Maya's chat (or a form, see RUNBOOK.md "Before you type"):

```
Approve this purchase
Buy 2 x 200 conference badges, delivered by Friday from Kestrelwick Badge Works for $400.00? These are demo sellers, and the payment is simulated: no money moves.

To answer Buy, type exactly: Buy
To decline, type exactly: Cancel
Any other reply is shown back to you and the question stays open. If you don't answer by <time ten minutes from now, for example 10:42 PM CST>, nothing will be paid.
```

Answer No: type `Cancel` (if it is a form, pick the decline option and send it; a form that times out, after 5 minutes, also ends this way, a typed question waits 10 minutes and shows nothing until you type again):

```
REFUSED: Not approved, so no mandate was signed and nothing was ordered.
```

Nothing was ordered and no mandate was signed.

### U4. Maya's window: buy

Ask again (`Buy 2 from Kestrelwick Badge Works's UCP catalog.`), then type exactly `Buy`.

**Expect:**

```
Ordered 2 x 200 conference badges, delivered by Friday from Kestrelwick Badge Works for $400.00 (order ord_...).
The order carries our evidence link (deal deal-...), and the signed record it links matches this purchase and names the checkout mandate your agent signed after you approved. The seller's endpoint keeps that record at /records/deal-....json, readable only with your key (the seller's window normally tells its owner that the order was placed: U5). Your History card has no public https address, so the order carries no pointer to it. These are demo sellers, and the payment is simulated: no money moves.
```

"Matches this purchase" means Maya's agent read the order back, followed the evidence link to the seller's signed capsules and compared what was bought, the total, the deal, the terms she read and the checkout mandate her agent signed (the seller's payment handler also checked the payment mandate before it placed the order). If the record does not match, the line says so instead and names what differs.

If the answer is `REFUSED: ... the History card was not built: the declaration or policy changed after the last checkpoint. The next checkpoint is due in about <n> minutes: ask again then. ...`, the demo is still within the first minutes after the seed: wait that long and ask for the purchase again. Nothing was ordered.

**See this step's JSON:** `../../.venv/bin/python -m ucp.show steps U4` (the checkout created (with the evidence link) and completed (with the AP2 mandate Maya's agent sent), the order read and the record fetch; the setup is in "See the UCP payloads" below).

### See the UCP payloads (after U4, in a terminal)

Maya's agent is a demo buyer and the payment is simulated. It is written for sellers made with this kit. Before it pays, it refuses: a profile whose evidence link config, record key, standing terms or public host are not as this kit writes them, or that is not strict JSON; a checkout that has expired, has a member or capability this kit does not write, an empty id, another item, price, total, deal id, History card or terms, or a merchant authorisation that is not the profile key's; a standing terms record that is missing, unsigned or different; and any of these it cannot read. It does not claim to accept and refuse exactly what another verifier does: the released `capsulectl` check planned in [actionstate#3142](https://github.com/action-state-group/actionstate/issues/3142) replaces these checks. The evidence link names Agent Action Capsules the seller signs with a record key its profile lists: its standing terms (`commerce.terms`), the deal (`commerce.deal`, committing to the completed checkout and the checkout mandate) and, once the order is delivered, the delivery (`commerce.order_entry`). Each link carries the capsule's `capsule_id` and an `https` address under the seller's public origin. The demo seller on this computer serves HTTP, so such an address only names a record: it is not a page to open, and Maya's agent reads it by its path through `ard_get`.

For an audience that wants the JSON: these commands print the payloads the sellers' endpoints serve, read only (signed reads under Maya's deal key; they order nothing and change nothing). Run them in the terminal set up as at the top of this runbook (the `export` line of RUNBOOK.md step 2 pasted in, the demo up), from the demo's `examples/ard` with its Python, as RUNBOOK.md steps 3 to 5 do:

```
cd ~/ard-demo/evidencebook-skills/examples/ard
../../.venv/bin/python -m ucp.show profile kestrel                 # the seller's UCP business profile
../../.venv/bin/python -m ucp.show search kestrel badges           # a catalog search answer
../../.venv/bin/python -m ucp.show checkout kestrel deal-<id>      # the checkout, after U4
../../.venv/bin/python -m ucp.show record kestrel deal-<id>        # the seller's signed deal record (a capsule)
../../.venv/bin/python -m ucp.show order kestrel deal-<id>         # the order
```

`steps` prints what Maya's agent sent and received in its last U1, U2 or U4, as it happened (not asked again): `../../.venv/bin/python -m ucp.show steps U4` shows each request and response in order, including the `complete_checkout` request with the mandate (`checkout_mandate`). Run it after the step in a terminal. Strings over 80 characters (a signed checkpoint, a signature, the checkout mandate her agent signed) are cut to their first 60 characters, followed by their full length, so there is less to scroll. SHA-256 digests are shown whole. Add `--full` (`... steps U4 --full`) to print everything, including the whole mandate.

`<id>` is the 12 characters after `deal-` in Maya's U4 reply ("deal deal-..."). `alder` works in place of `kestrel` for the first two. The command reads `ARD_HOME` (default `~/.config/ard-commerce-demo`) for Maya's key.

**Point at:**

- `profile`: under `capabilities`, `org.agentactioncapsule.shopping.evidence_link` (our evidence link) and `dev.ucp.common.payment.ap2_mandate` (the AP2 mandate capability the seller requires), beside the UCP shopping ones.
- `checkout`: the `org.agentactioncapsule.shopping.evidence_link` object (the `deal_id`; `terms`, the link to the capsule over the seller's signed terms; no `buyer_card`: Maya's History card has no public `https` address, so the order carries no pointer to it) and `ap2.merchant_authorization`, the seller's signature over the checkout as printed here (now `completed`, with the order in it). The line items and totals are in cents (`20000` is $200.00).
- `record`: the deal capsule (`effect.type` `commerce.deal`): `external_ref` is the deal id, `response_digest` commits to the completed checkout, `references` cite the terms capsule, that checkout and Maya's checkout mandate, and `signature` is the seller's under its record key.
- `order`: the UCP order. Its evidence link has the same `deal_id`, a `deal` link to that capsule (its `capsule_id` and address) and, once the order is delivered, `records` with the delivery's capsule.

The checkout mandate her agent signed appears only in `steps U4`, as the `checkout_mandate` in the `complete_checkout` request her agent sent. Her agent's platform key signs it only after she approves, it goes to the seller inside `complete_checkout` and is checked there, and the seller does not serve it back, so `checkout`, `record` and `order` do not show it. Besides that request, the audience sees the capability in `profile`, and an order this seller places only with a valid mandate. The record and the checkout are readable only with the key that opened the checkout; another key is told there is no such page.

### U5. The seller side

The order and its signed records live in the seller's endpoint, which the demo serves; the record is read only with Maya's key, through ARD (`/records/deal-<id>.json`), which is what Maya's agent did in U4. Kestrelwick's own window normally tells its owner that the order was placed, once per order (a buyer's retry adds no second line), but the line comes when the seller's agent is asked: it does not appear by itself in the chat. Its activity (`ard_seller_activity`, the window's first reply) lists it too. Type this into Kestrelwick's window:

```
Call ard_seller_watch.
```

The seller's agent does not repeat a tool's lines, so open the `ard_seller_watch` block in the chat to read them.

**Expect:** the tool prints what your shop did since the window's first reply (waiting up to 50 seconds if there is nothing new), and among it this line for the order:

```
Order placed through your UCP catalog: 2 x 200 conference badges, delivered by Friday, $400.00 in all, order ord_.... It carries the buyer's evidence link (deal deal-...). The payment is simulated: no money moved. Your shop marked the order delivered; the delivery is simulated too, so nothing was shipped. Your History card does not count this order: there is no agreement signed by both sides.
```

It says "placed", not paid; the delivery is simulated. Type the same line again: the order is not shown a second time. Quit Kestrelwick's window and open it again with the same link: its first reply, the activity, lists the order again, because the seller's home keeps it (`.ucp-orders-kestrel.jsonl` in the demo's home folder, `~/.config/ard-commerce-demo` by default). The activity has just shown it, so the typed watch then prints no second copy. Aldermoss's window has the same tool and shows no line for an order Kestrelwick took.

### U5b. Maya's window: ask about the order

After U5 (the seller's window has marked the order delivered), ask Maya's agent:

```
Has my Kestrelwick Badge Works order been delivered?
```

**Expect:** her agent reads the order again from the seller and says:

```
Kestrelwick Badge Works marked order ord_... as delivered. The delivery is simulated: nothing was shipped. The order and the signed record it links still match this purchase (deal deal-...). These are demo sellers, and the payment is simulated: no money moves.
```

Asked before U5, the same question answers `Kestrelwick Badge Works has not marked order ord_... as delivered yet.` When the seller cannot be reached (U6) it answers `could not be checked just now (...)`, never that the order does not match. `../../.venv/bin/python -m ucp.show order kestrel deal-<id>` prints the order itself: after the delivery its line is `fulfilled` and `fulfillment.events` holds one `delivered` event (simulated).

### U6. A seller whose window is closed

Close Kestrelwick's Goose window (its close button), then in Maya's window:

```
Find conference badges in the UCP catalogs.
```

**Expect:** Kestrelwick is left out, Aldermoss is listed:

```
Kestrelwick Badge Works: the seller's window is not running, so it is left out. These are demo sellers, and the payment is simulated: no money moves.
```

Then `Buy 2 from Kestrelwick Badge Works's UCP catalog.` is refused and nothing is ordered (`REFUSED: Kestrelwick Badge Works's window is not running, so nothing new was ordered. Start it, search again, then order. ...`). A seller whose window is open again is listed again by the next search; to reopen one window, print its link and open it as in RUNBOOK.md "the seller who goes dark" step 4 (`open-windows.py --only kestrel --print`, with `--rail fake` added on the older msat run, then `open '<the link it printed>'`).

**Known, not yet fixed:** the first search right after a window closes can show Goose's own `The search didn't go through. The tool returned this error: Connection closed` in place of the line above. Ask again (evidencebook#2109 tracks it).

### U7. Shut down and reset

As in RUNBOOK.md "Shut down and reset": quit Goose and run `demo.py reset --end-of-run`, then check nothing of the demo is left running.

## What this does not show

- A real payment, a real seller or real money: the payment handler is simulated and the sellers are the demo's.
- A second buyer, or a price the buyer and seller negotiate: the price is the catalog's.

## The strict History card rule (optional run)

A normal run sends no request to a seller before paying. To run the strict rule, with sellers on this
computer (not hosted ones):

1. In Maya's window type: "Require a History card stamped after I ask to buy." Click **Require it**.
2. Buy as usual. Before the payment question the step says "Your strict rule asks for a History card
   stamped after you asked to buy." and waits for the seller's next scheduled time-stamp, up to 2.5 minutes.
3. The purchase goes on once the seller has that card. If none comes, or its time-stamp cannot be
   checked, nothing is bought and the step says why.
4. To turn it off, type "Stop requiring a new History card." and click **Stop requiring it**.

The witness must be on (`ARD_WITNESS` unset): without it no stamp can be checked, so nothing is bought.

