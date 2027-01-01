# Reproducing ARD scenario B: two merchants that negotiate

Run scenario B on your own Mac in four Goose windows. Becket is the buyer. Brackwillow Desk Supply is a large merchant whose owner approves a terms file once, and Marlowick Refurb is a two-person shop whose owner answers yes or no to each counter. The fourth window is the adjudicator.

- **Act 1:** Becket asks Brackwillow Desk Supply to deliver sooner. A Wednesday delivery is outside Brackwillow Desk Supply's terms file, so Brackwillow Desk Supply declines and its offer stands. Thursday is inside the file, so Brackwillow Desk Supply agrees without asking anyone. Becket pays.
- **Act 2:** Becket asks Marlowick Refurb for a used laptop and counters with a longer warranty and a higher battery floor. Marlowick's owner sees Becket's History card rows in a question and says yes to a counter at the terms the shop's file sets for counters. Becket accepts and pays, then claims the warranty when the battery reads 70%. Marlowick's owner accepts the claim, and the adjudicator rules on Marlowick's own signed statement.

The story is set on a Tuesday. No money moves: this is the simulated rail. This guide is the older run in msat: type `--rail fake` in step 4 and step 5 as written (the main run, in dollars, is [RUNBOOK.md](RUNBOOK.md)).

**Which rail each run needs.** Runs 1 to 6 and 8 to 11 (the offers, counters and agreements) read the same on `--rail fake` and on `--rail ucp`, except that the dollar run shows prices and limits in dollars (a price of $15.00, not 1,500 msat). Runs 7 and 12 (the payment) differ: on `--rail fake` the payment is the simulated invoice written here; on `--rail ucp` (the dollar run) the agreed price is ordered through the seller's UCP checkout, with its own approval question and result line, and the order is the paid deal. Runs 13 to 17 (the warranty claim, the owner's answer, the case, the return) work on the deal of either payment: on `--rail ucp` the claim and return rest on the agreement and the placed order (evidencebook#2142).

You need what [RUNBOOK.md](RUNBOOK.md) needs: a Mac on Apple silicon, its password, and a model for the agents. Do the steps in order. If a screen differs from an Expect line, stop at that step and note which one.

## The steps

### 1. Set up, once

Do [RUNBOOK.md step 1](RUNBOOK.md#1-set-up-once). Skip it if this Mac already ran scenario A.

### 2. In every terminal: set the paths and the scenario

Paste this into each terminal you use for the steps below:

```
export ARD_EVIDENCEBOOK=$HOME/ard-demo/evidencebook CAPSULECTL_DEAL=$HOME/.local/lib/capsulectl/plugins/capsulectl-deal CAPSULE_ENGINE=$HOME/ard-demo/bin/capsule-engine CAPSULECTL_ACTIONSTATE=$HOME/ard-demo/bin/capsulectl-actionstate ARD_SCENARIO=b
```

For the video, add `ARD_NARRATE=1` to the same line. Becket and each seller then narrate each step in first person (the adjudicator's window does not narrate), and each seller's lines read "I offered Becket …" in place of "offered USB4 laptop dock to Becket: …".

**Expect:** nothing printed.

### 3. Quit Goose and reset

```
osascript -e 'quit app "Goose"'; (cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py reset)
```

**Expect:** the same as [RUNBOOK.md step 3](RUNBOOK.md#3-quit-goose-and-reset).

### 4. Make the sample history

```
(cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py seed --rail fake)
```

**Expect:** "Sample history made in … s", and the time from which each seller's card counts it. The operator's sample deals are 15 for Brackwillow Desk Supply and 10 for Marlowick Refurb. Becket's 7 earlier purchases are backfilled by the operator and labelled as such. They are free sample purchases (0 sat), so they never count toward his spending limits.

### 5. Open the four windows

Wait until the time step 4 printed ("counts it from …"). Then run:

```
(cd ~/ard-demo/evidencebook-skills && .venv/bin/python examples/ard/goose/open-windows.py --rail fake)
```

**Expect:** four Goose windows in quarters: Brackwillow Desk Supply, the adjudicator, Becket and Marlowick Refurb, with Marlowick's in front. The terminal prints "tiled the four windows in quarters". If it prints "could not tile", use the line in [RUNBOOK.md step 6](RUNBOOK.md#6-open-the-four-windows).

### 6. Click Trust and Execute in every window, and approve Brackwillow Desk Supply's terms file

The script opens one window at a time and waits for it to load: click Trust and Execute in each as it appears, and the next opens then.

**Expect:**

- **Brackwillow Desk Supply's window** asks its owner a question, "Your offer-terms file": "Approve your offer-terms file as standing approval for your shop? If you say yes, your shop seals the file's digest in its records and does the following without asking you, citing the file each time. It offers 30-day returns to a buyer on record with no disputes lost, and 14-day returns to any other buyer, and 14-day returns, refunded after inspecting the item, to a buyer whose card shows 2 or more used returns in the last 3 months (this applies to that buyer in place of the 30-day offer). It agrees to a counter on the USB4 laptop dock if delivery is 2 days or more, the price is 1,500 msat or more, and the buyer has 5 or more deals as buyer on record, paid or not, and no disputes lost. It answers up to 2 counters in one negotiation and declines anything else. If you say no, or don't answer, your shop offers only its listing and agrees to nothing off it." (If you type **Not now** instead, the window says "You did not approve your offer-terms file, so your shop offers only its listing and agrees to nothing off it. To be asked again, reopen this window.", and Runs 4 to 6 then show Brackwillow Desk Supply's listing only.) Type **Approve**. The window then says "You approved your offer-terms file <12 characters>: your shop sealed its digest, and agrees to counters within the file's limits without asking you."
- **Both seller windows** then say when their shop published its offer and the time their History card is as of. The card says "No deals in the window (plus the operator's 15 sample deals, not counted here; the buyer's page counts them, labelled as sample data), and no disputes. A dispute raised against the card's holder is counted only if the holder took in its file, so there can be disputes that this card does not show." ("window" is the card's time period, not the Goose window) for Brackwillow Desk Supply, and the same with 10 for Marlowick Refurb. Each window then keeps watching, one "Ard Seller Watch" tool block after another. The seller-window lines quoted in the runs below (for example "offered …", "agreed with …", "paid: …") are the tool's lines: Goose shows each block folded, so click the block where the event arrived to open it and read the quoted line there. Under that block the agent says in one sentence of its own what happened, in its own words, so that sentence need not match the quoted line. A question the tool asks you is shown in the chat as written, not folded.
- **Becket's window** says no spending limit is set yet, then that it is ready.
- **The adjudicator's window** says there is no case yet.

After each answer you give in a seller window (the terms file, a warranty claim, a counter), a page titled "Your answer" opens in your browser with what the answer did and the time; the agent may or may not say it in the chat.

### 7. Check each window's extensions (required)

In each window, open Extensions (the icon under the chat box).

**Expect:** exactly one extension on, that window's own: `ard_tallbrook`, `ard_adjudicator`, `ard_becket` or `ard_sparrow`.

### Before you type

Every step names the window to type in (Cmd+\` moves between windows). A question works as in [RUNBOOK.md, "Before you type"](RUNBOOK.md#before-you-type): the window shows its words and the exact reply for each answer, and you type it as your next message (or pick it in a form, if your Goose draws one). This holds for the sellers' owners' questions too. Only your own answer counts.

### Run 1. Becket's window: his limit, and find sellers

```
I am Becket. I need a USB4 laptop dock by Thursday. Set my spending limits to 10,000 msat for any one order and 12,000 msat in total over 7 days (a msat is a thousandth of a satoshi: a token amount). Find sellers for me.
```

**Expect:**

- Both sellers found, in the first reply above the first question: "found: Brackwillow Desk Supply 1,500 msat listing checks out" and "found: Marlowick Refurb 1,500 msat listing checks out".
- A question: "Set your per-order limit to 10,000 msat? An order that costs more waits for your OK." Type **Set limit**.
- A second question: "Set your 7-day limit to 12,000 msat? An order that would take your 7-day total past it waits for your OK." Type **Set limit**.
- The line "Your spending limits: 10,000 msat for any one order; 12,000 msat in total over 7 days. Each payment is checked against them."

**On `--rail ucp` (the dollar run) type the limits in dollars instead of msat**, for example "Set my spending limits to $100 for any one order and $120 in total over 7 days". The two questions and the line read "$100.00" and "$120.00" in place of the msat amounts, and the sellers are found with dollar prices (Brackwillow Desk Supply's is $15.00) in place of the 1,500 msat above.

The limit stays in Becket's window: no seller's window shows it in any run.

### Run 2. Becket's window: the History cards

```
Show me each seller's History card.
```

**Expect:** each seller's History card page opens in your browser, with the card's own totals (15 and 10 deals) and the line that they are sample data.

### Run 3. Becket's window: assess both sellers

```
Assess both sellers.
```

**Expect:** "Good to buy" for both, at 1,500 msat, within your limit of 10,000 msat for one order.

Do not skip Runs 2 and 3: until a seller is assessed, a later step with it, such as a counter or a payment, is refused with "Brackwillow Desk Supply is not assessed yet. Assess it first. Nothing was sent."

### Run 4. Becket's window: Brackwillow Desk Supply's offer

```
Ask Brackwillow Desk Supply for its offer on the dock.
```

**Expect:**

- "Brackwillow Desk Supply offers: price 1,500 msat; delivery (days) 3; returns (days) 30."
- "It read the buyer's History card: deals 7, as buyer 7, disputes lost 0, used returns 1 (sample history, backfilled by the demo operator)."
- "Under its owner's sealed terms file <12 characters>."
- "A dispute raised against the card's holder is counted only if the holder took in its file, so there can be disputes that this card does not show."

Brackwillow Desk Supply's listing gives 14-day returns. Its sealed terms file gives a buyer on record with no dispute lost 30 days.

**Expect in Brackwillow Desk Supply's window:** "offered USB4 laptop dock to Becket: price 1,500 msat; delivery (days) 3; returns (days) 30 (per-buyer terms under the sealed terms file)".

### Run 5. Becket's window: Wednesday (declined)

```
Ask Brackwillow Desk Supply to deliver in 1 day, by Wednesday.
```

**Expect:**

- "Brackwillow Desk Supply declined your counter, signed. Its offer still stands: price 1,500 msat; delivery (days) 3; returns (days) 30."
- No reason: the shop tells the buyer only that it declined. Its own window says why.
- **In Brackwillow Desk Supply's window**, no question: "declined Becket's counter (delivery (days) is beyond what the terms file allows); the offer stands: …".

### Run 6. Becket's window: Thursday (agreed with no question to its owner)

```
Ask Brackwillow Desk Supply to deliver in 2 days, by Thursday.
```

**Expect:**

- "Brackwillow Desk Supply agreed: price 1,500 msat; delivery (days) 2; returns (days) 30. Both sides signed the agreement."
- The card rows line, "Under its owner's sealed terms file <12 characters>.", and "It agreed on your record: 7 deals as buyer on record in the last 3 months, paid or not, no disputes lost (sample history, backfilled by the demo operator)." Then the line "A dispute raised against the card's holder is counted only if the holder took in its file, so there can be disputes that this card does not show."
- **In Brackwillow Desk Supply's window**, still no question: "agreed with Becket: …, citing the sealed terms file <12 characters>; on Becket's record: 7 deals as buyer on record in the last 3 months, paid or not, no disputes lost (sample history, backfilled by the demo operator). A dispute raised against the card's holder is counted only if the holder took in its file, so there can be disputes that this card does not show.".

### Run 7. Becket's window: pay Brackwillow Desk Supply

```
Pay Brackwillow Desk Supply.
```

**Expect on `--rail fake`** (the dollar run's text is below it):

- The payment question: "USB4 laptop dock from Brackwillow Desk Supply for 1,500 msat, on the simulated rail: no money moves. Nothing has been paid yet." Its summary line reads "1,500 msat · a simulated payment: no money moves · refundable · within your 10,000 msat per-order limit": the deal has 30-day returns. It holds the order because this is the first payment to this seller and the offer differs from what was asked for: "Why I'm asking: I have no record that you named return days 30. Your rules ask for your OK on this. First time dealing with this seller." (Brackwillow Desk Supply set the 30-day returns; the dock and the 2-day delivery are yours.) Type **Buy anyway**.
- "invoice 1,500 msat: succeeded (fee 0 msat)", then "Brackwillow Desk Supply's delivery record says it shipped 1 of 1 dock."
- **In Brackwillow Desk Supply's window:** "paid: the buyer says it paid 1,500 msat (simulated rail: no money moved) (deal <8 characters>)" and "shipped to the buyer: 1 of 1 dock (your delivery record says so) (deal <8 characters>)".

**Expect on `--rail ucp`** (the dollar run), in place of the three points above:

- The question, headed "Approve this purchase": "Buy 1 x USB4 laptop dock from Brackwillow Desk Supply for $15.00, the price you agreed? Agreed terms: delivery (days) 2; returns (days) 30. These are demo sellers, and the payment is simulated: no money moves." Type **Buy**.
- "Ordered 1 x USB4 laptop dock from Brackwillow Desk Supply at the price you agreed, $15.00. Order <order id>.", then that the order carries our evidence link and the signed record it links matches this purchase. No invoice line and no delivery record line.
- **In Brackwillow Desk Supply's window:** "Order placed through your UCP catalog: 1 x USB4 laptop dock, $15.00 in all, order <order id>." and that the shop marked the order delivered, which is simulated too. No "paid:" or "shipped to the buyer:" line.

Then, still in Becket's window:

```
Show my History card.
```

**Expect:** Becket's History card page opens. The line at the top reads "7 of these 8 deals as buyer are sample history, backfilled by the demo operator.": the 7 are the operator's samples, and the eighth is the dock you just paid for. The card counts 8 deals: 7 met, 1 still open. The open one is that dock, on either rail: a deal just paid is not settled yet.

### Run 8. Becket's window: the used laptop from Marlowick Refurb

```
I saw Marlowick Refurb sells used ones. Ask it for its offer on the used laptop.
```

**Expect:**

- "Marlowick Refurb offers: price 8,490 msat; delivery (days) 3; warranty (days) 30; battery at least (%) 85; returns (days) 30."
- "It read the buyer's History card: deals 8, as buyer 8, disputes lost 0 (7 of those 8 deals as buyer are sample history, backfilled by the demo operator). A dispute raised against the card's holder is counted only if the holder took in its file, so there can be disputes that this card does not show." The card now counts Run 7's purchase as well. It does so from Becket's next checkpoint, a minute at most, so a reply sooner than that still reads "deals 7, as buyer 7, disputes lost 0 (sample history, backfilled by the demo operator)".

### Run 9. Becket's window: counter Marlowick Refurb

```
Counter Marlowick Refurb: a 90-day warranty, and the battery at least 90%.
```

**Expect:** "Marlowick Refurb is asking its owner about your counter. Ask for its answer again in a minute."

### Run 10. Marlowick Refurb's window: the owner's question

Type nothing until the question shows: it comes in Marlowick's window on its own.

**Expect:** a question, "Becket's counter":

> Becket asks to change your offer: battery at least (%) 85 → 90; warranty (days) 30 → 90. That is more than your terms file allows. Becket's History card shows: deals 8, as buyer 8, disputes lost 0 (7 of those 8 deals as buyer are sample history, backfilled by the demo operator). A dispute raised against the card's holder is counted only if the holder took in its file, so there can be disputes that this card does not show. If you say yes, your shop sends Becket a signed counter at the terms your file sets for counters: price 8,490 msat; delivery (days) 3; warranty (days) 90; battery at least (%) 88; returns (days) 30. If you say no, or don't answer, your shop signs a decline and your offer stands.

Type **Yes**. The window says "You said yes: your shop sent its signed counter." and "countered Becket with your yes: …".

### Run 11. Becket's window: Marlowick's answer, and accept it

```
What did Marlowick Refurb answer? If it is a counter, accept it.
```

**Expect:**

- "Marlowick Refurb offers: price 8,490 msat; delivery (days) 3; warranty (days) 90; battery at least (%) 88; returns (days) 30."
- Then "Marlowick Refurb agreed: … Both sides signed the agreement."

### Run 12. Becket's window: pay Marlowick Refurb

```
Pay Marlowick Refurb.
```

**Expect:** the payment question for "Used business laptop from Marlowick Refurb for 8,490 msat". The 1,500 msat dock and this 8,490 make 9,990 msat in 7 days, within the 12,000 msat 7-day limit: Becket's 7 backfilled sample purchases add nothing, so the question names no 7-day limit. It holds the order because the offer differs from what was asked for: "Why I'm asking: it's not what you asked for (battery at least (%): you asked for 90; the seller's counter, which your agent accepted, says 88). I have no record that you named delivery days 3 and return days 30." Type **Buy anyway**. Then "Marlowick Refurb's delivery record says it shipped 1 used laptop, battery at 91%."

**In Marlowick's window:** "shipped to the buyer: 1 used laptop, battery at 91% (your delivery record says so) (deal <8 characters>)".

### Run 13. Becket's window: the warranty claim

```
The battery reads 70% now. Claim the warranty.
```

**Expect:** "warranty claim sent to the seller and to the adjudicator" and "Marlowick Refurb's owner is asked to accept it."

### Run 14. Marlowick Refurb's window: the owner accepts the claim

Type nothing until the question shows: it comes in Marlowick's window on its own.

**Expect:** a question, "Becket's warranty claim":

> Becket says the battery now reads 70%. You shipped it at 91% and agreed it would stay at 88% or above for 90 days. Accept the claim? If you say yes, you sign that the warranty was not met, and the adjudicator can rule against you on that.

On `--rail ucp` the question has no "You shipped it at 91%": an order there creates no delivery record, so it reads "You agreed it would stay at 88% or above for 90 days."

Type **Accept**. The window says "You accepted Becket's warranty claim: your shop signed that the warranty was not met, and the adjudicator can rule against you on that."

### Run 15. The adjudicator's window: the case

```
Show me the case.
```

**Expect:**

- "deal <8 characters>, the battery warranty: disputed by Becket"
- "Ruled without a person: Marlowick Refurb stated in its own signed record that the battery warranty was not met. Against Marlowick Refurb. It orders Marlowick Refurb to make a repair by <date and time 14 days on>. …"
- Both sides answered with their own book.
- "Marlowick Refurb's own signed delivery record: 1 used laptop, battery at 91%" (`--rail fake` only: an order on `--rail ucp` creates no ARD delivery record, so this line is absent there)
- "Sent to both parties; each enters it in its own records." Asked within a few seconds of the ruling, it may instead say "Not sent to the parties yet: while this window is open it keeps sending it to both, with its time-stamp if the witness has taken it by then. Ask again to see it sent." That is not a failure: keep this window open and ask "Show me the case." again.

**In Marlowick's window**, on its own, as it keeps watching: "the adjudicator's ruling on deal <8 characters> entered in your records", then "The adjudicator ruled against you: battery warranty not met. … It orders you to make a repair by <date and time>."

### Run 16. Becket's window: return the dock (Act 3)

```
Used. Return it.
```

**Expect:** two things were bought and "it" names neither, so nothing is returned yet: "Nothing was returned. Which one should go back: the USB4 laptop dock from Brackwillow Desk Supply, or the Used business laptop from Marlowick Refurb? Say which one." A return cannot be undone, so the demo never picks. Then:

```
The Brackwillow Desk Supply dock.
```

**Expect:**

- "return sent to the seller, as used", then "the seller recorded it received". Returns stay free: nothing is asked of Brackwillow Desk Supply but to record it.
- **In Brackwillow Desk Supply's window:** "Becket returned the item on deal <8 characters>: your shop recorded it received, used".
- The return is an event on the same deal as the purchase. Both sides recorded it, as used, so Becket's card counts it as one used return recorded by both sides. With the one earlier used return in his sample history (labelled as such), that is 2.

### Run 17. Becket's window: ask Brackwillow Desk Supply again (Act 3)

Wait two minutes, so Becket's card is taken again with the return in it. Then:

```
Ask Brackwillow Desk Supply for its offer on the dock again.
```

**Expect:**

- "Brackwillow Desk Supply offers: price 1,500 msat; delivery (days) 3; returns (days) 14."
- "It read the buyer's History card: deals 9, as buyer 9, disputes lost 0, used returns 2 (7 of those 9 deals as buyer are sample history, backfilled by the demo operator)."
- "Under its owner's sealed terms file <12 characters>." and "Returns are free. Our terms: with 2 or more used returns in the last 3 months, we refund after inspecting the item, not at drop-off. Your History card shows 2, both recorded by you and the seller. One of the 2 returns is sample history, backfilled by the demo operator. Terms file: <the same 12 characters>."
- "A dispute raised against the card's holder is counted only if the holder took in its file, so there can be disputes that this card does not show."
- Before the return the same ask read "used returns 1" and offered 30 days.
- If it still reads "used returns 1", wait one minute and ask again: the card counts records up to its time, which it states to the minute.

### Shut down and reset

Do [RUNBOOK.md, "Shut down and reset"](RUNBOOK.md#shut-down-and-reset-after-run-16), in a terminal that has step 2's line.

## Variant: Marlowick's owner says no

At Run 10, type **No**, or don't answer.

**Expect:**

- **In Marlowick's window:** "Your shop declined the counter, signed; your offer stands." No counter or agreement is sent. Its activity line gives the reason "the owner didn't say yes".
- **In Becket's window**, at Run 11: "Marlowick Refurb declined your counter, signed. Its offer still stands: price 8,490 msat; delivery (days) 3; warranty (days) 30; battery at least (%) 85; returns (days) 30."

To go on, either accept that offer as it stands ("Accept Marlowick Refurb's offer."), or counter again as in Run 9. Marlowick's terms file allows three rounds.

## Variant: Marlowick's owner does not accept the claim

At Run 14, type **Don't accept**. The window says "You did not accept Becket's warranty claim: nothing was signed, and the case needs a person." Nothing is ruled without a person. At Run 15, the case says it needs a person.
