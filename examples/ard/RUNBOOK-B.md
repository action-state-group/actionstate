# Reproducing ARD scenario B: two merchants that negotiate

Run scenario B on your own Mac in four Goose windows. Becket is the buyer. Summit is a large merchant whose owner approves a terms file once, and Sparrow Refurb is a two-person shop whose owner answers yes or no to each counter. The fourth window is the adjudicator.

- **Act 1:** Becket asks Summit to deliver sooner. A Wednesday delivery is outside Summit's terms file, so Summit declines and its offer stands. Thursday is inside the file, so Summit agrees without asking anyone. Becket pays.
- **Act 2:** Becket asks Sparrow Refurb for a used laptop and counters with a longer warranty and a higher battery floor. Sparrow's owner sees Becket's History card rows in a question and says yes to a counter at the most the shop's file allows. Becket accepts and pays, then claims the warranty when the battery reads 70%. Sparrow's owner accepts the claim, and the adjudicator rules on Sparrow's own signed statement.

No money moves: this is the simulated rail.

You need what [RUNBOOK.md](RUNBOOK.md) needs: a Mac on Apple silicon, its password, and a model for the agents. Do the steps in order. If a screen differs from an Expect line, stop at that step and note which one.

## The steps

### 1. Set up, once

Do [RUNBOOK.md step 1](RUNBOOK.md#1-set-up-once). Skip it if this Mac already ran scenario A.

### 2. In every terminal: set the paths and the scenario

Paste this into each terminal you use for the steps below:

```
export ARD_EVIDENCEBOOK=$HOME/ard-demo/evidencebook CAPSULECTL_DEAL=$HOME/.local/lib/capsulectl/plugins/capsulectl-deal CAPSULE_ENGINE=$HOME/ard-demo/bin/capsule-engine CAPSULECTL_ACTIONSTATE=$HOME/ard-demo/bin/capsulectl-actionstate ARD_SCENARIO=b
```

For the video, add `ARD_NARRATE=1` to the same line. Each party then narrates each step in first person, and each seller's lines read "I offered Becket …" in place of "offered USB4 laptop dock to Becket: …".

**Expect:** nothing printed.

### 3. Quit Goose and reset

```
osascript -e 'quit app "Goose"'; (cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py reset)
```

**Expect:** the same as [RUNBOOK.md step 3](RUNBOOK.md#3-quit-goose-and-reset).

### 4. Make the sample history

```
(cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py seed)
```

**Expect:** "Sample history made in … s", and the time from which each seller's card counts it. The operator's sample deals are 15 for Summit and 10 for Sparrow Refurb. Becket's 7 earlier purchases are backfilled by the operator and labelled as such.

### 5. Open the four windows

Wait until the time step 4 printed ("counts it from …"). Then run:

```
(cd ~/ard-demo/evidencebook-skills && .venv/bin/python examples/ard/goose/open-windows.py --rail fake)
```

**Expect:** four Goose windows in quarters: Summit, the adjudicator, Becket and Sparrow Refurb, with Sparrow's in front. The terminal prints "tiled the four windows in quarters". If it prints "could not tile", use the line in [RUNBOOK.md step 6](RUNBOOK.md#6-open-the-four-windows).

### 6. Click Trust and Execute in every window, and approve Summit's terms file

Click each window once to bring it forward, then click Trust and Execute in it.

**Expect:**

- **Summit's window** asks its owner a question, "Your offer-terms file": "Approve your offer-terms file as standing approval for your shop? If you say yes, your shop seals it in its records, offers each buyer the file's terms for that buyer's record, and agrees to a buyer's counter inside the file's auto-agree bounds without asking you, citing the file each time. If you say no, or don't answer, your shop offers only its listing and agrees to nothing off it." Type **Approve**. The window then says "You approved your offer-terms file <12 characters>: your shop sealed it, and agrees inside its bounds without asking you."
- **Both seller windows** then say when their shop published its offer and the time their History card is as of. The card says "No deals in the window (plus the operator's 15 sample deals, not counted), and no disputes." for Summit, and the same with 10 for Sparrow Refurb. Each window then keeps watching: a new event shows in it as it happens.
- **Becket's window** says no spending limit is set yet, then that it is ready.
- **The adjudicator's window** says there is no case yet.

### 7. Check each window's extensions (required)

In each window, open Extensions (the icon under the chat box).

**Expect:** exactly one extension on, that window's own: `ard_summit`, `ard_adjudicator`, `ard_becket` or `ard_sparrow`.

### Before you type

Every step names the window to type in (Cmd+\` moves between windows). A question works as in [RUNBOOK.md, "Before you type"](RUNBOOK.md#before-you-type): the window shows its words and the exact reply for each answer, and you type it as your next message (or pick it in a form, if your Goose draws one). This holds for the sellers' owners' questions too. Only your own answer counts.

### Run 1. Becket's window: his limit, and find sellers

```
I am Becket. I need a USB4 laptop dock by Thursday. Set my spending limit to 10,000 msat for any one order (a msat is a thousandth of a satoshi: a token amount). Find sellers for me.
```

**Expect:**

- A question: "Set your per-order limit to 10,000 msat? An order that costs more waits for your OK." Type **Set limit**.
- Both sellers found: "found: Summit 1,500 msat listing checks out" and "found: Sparrow Refurb 1,500 msat listing checks out".
- The line "Your spending limits: 10,000 msat for any one order. …".

The limit stays in Becket's window: no seller's window shows it in any run.

### Run 2. Becket's window: the History cards

```
Show me each seller's History card.
```

**Expect:** each seller's History card page opens in your browser, with no deals in the window and the operator's sample deals (15 and 10) not counted.

### Run 3. Becket's window: assess both sellers

```
Assess both sellers.
```

**Expect:** "Good to buy" for both, at 1,500 msat, within your limit of 10,000 msat for one order.

### Run 4. Becket's window: Summit's offer

```
Ask Summit for its offer on the dock.
```

**Expect:**

- "Summit offers: price (msat) 1,500; delivery (days) 3; returns (days) 30."
- "It read the buyer's History card: deals 7, bought 7, disputes lost 0."
- "Under its owner's sealed terms file <12 characters>."

Summit's listing gives 14-day returns. Its sealed terms file gives a buyer on record with no dispute lost 30 days.

**Expect in Summit's window:** "offered USB4 laptop dock to Becket: price (msat) 1,500; delivery (days) 3; returns (days) 30 (per-buyer terms under the sealed terms file)".

### Run 5. Becket's window: Wednesday (declined)

```
Ask Summit to deliver in 1 day, by Wednesday.
```

**Expect:**

- "Summit declined your counter, signed. Its offer still stands: price (msat) 1,500; delivery (days) 3; returns (days) 30."
- "Why: delivery (days) is beyond what the terms file allows."
- **In Summit's window**, no question: "declined Becket's counter (delivery (days) is beyond what the terms file allows); the offer stands: …".

### Run 6. Becket's window: Thursday (agreed with no question to its owner)

```
Ask Summit to deliver in 2 days, by Thursday.
```

**Expect:**

- "Summit agreed: price (msat) 1,500; delivery (days) 2; returns (days) 30. Both sides signed the agreement."
- The card rows line, and "Under its owner's sealed terms file <12 characters>."
- **In Summit's window**, still no question: "agreed with Becket: …, citing the sealed terms file <12 characters>".

### Run 7. Becket's window: pay Summit

```
Pay Summit.
```

**Expect:**

- The payment question: "USB4 laptop dock from Summit for 1,500 msat, on the simulated rail: no money moves. Nothing has been paid yet." It holds the order because this is the first payment to this seller and is not refundable. Its "Why I'm asking" names the delivery and return days, which your ask did not name in those words. Type **Buy anyway**.
- "invoice 1,500 msat: succeeded (fee 0 msat)", then "Summit's delivery record says it shipped 1 of 1 dock."
- **In Summit's window:** "paid: the buyer says it paid 1,500 msat (simulated rail: no money moved) (deal <8 characters>)" and "shipped to the buyer: 1 of 1 dock (your delivery record says so) (deal <8 characters>)".

### Run 8. Becket's window: the used laptop from Sparrow Refurb

```
I saw Sparrow Refurb sells used ones. Ask it for its offer on the used laptop.
```

**Expect:**

- "Sparrow Refurb offers: price (msat) 8,490; delivery (days) 3; warranty (days) 30; battery at least (%) 85; returns (days) 30."
- "It read the buyer's History card: deals 7, bought 7, disputes lost 0."

### Run 9. Becket's window: counter Sparrow Refurb

```
Counter Sparrow Refurb: a 90-day warranty, and the battery at least 90%.
```

**Expect:** "Sparrow Refurb is asking its owner about your counter. Ask for its answer again in a minute."

### Run 10. Sparrow Refurb's window: the owner's question

Type nothing until the question shows: it comes in Sparrow's window on its own.

**Expect:** a question, "Becket's counter":

> Becket asks to change your offer: battery at least (%) 85 → 90; warranty (days) 30 → 90. That is more than your terms file allows. Becket's History card shows: deals 7, bought 7, disputes lost 0. If you say yes, your shop sends Becket a signed counter at the most your file allows: price (msat) 8,490; delivery (days) 3; warranty (days) 90; battery at least (%) 88; returns (days) 30. If you say no, or don't answer, your shop signs a decline and your offer stands.

Type **Yes**. The window says "You said yes: your shop sent its signed counter." and "countered Becket with your yes: …".

### Run 11. Becket's window: Sparrow's answer, and accept it

```
What did Sparrow Refurb answer? If it is a counter, accept it.
```

**Expect:**

- "Sparrow Refurb offers: price (msat) 8,490; delivery (days) 3; warranty (days) 90; battery at least (%) 88; returns (days) 30."
- Then "Sparrow Refurb agreed: … Both sides signed the agreement."

### Run 12. Becket's window: pay Sparrow Refurb

```
Pay Sparrow Refurb.
```

**Expect:** the payment question for "Used business laptop from Sparrow Refurb for 8,490 msat". Type **Buy anyway**. Then "Sparrow Refurb's delivery record says it shipped 1 used laptop, battery at 91%."

**In Sparrow's window:** "shipped to the buyer: 1 used laptop, battery at 91% (your delivery record says so) (deal <8 characters>)".

### Run 13. Becket's window: the warranty claim

```
The battery reads 70% now. Claim the warranty.
```

**Expect:** "warranty claim sent to the seller and to the adjudicator" and "Sparrow Refurb's owner is asked to accept it."

### Run 14. Sparrow Refurb's window: the owner accepts the claim

Type nothing until the question shows: it comes in Sparrow's window on its own.

**Expect:** a question, "Becket's warranty claim":

> Becket says the battery now reads 70%. You shipped it at 91% and agreed it would stay at 88% or above for 90 days. Accept the claim? If you say yes, you sign that the warranty was not met, and the adjudicator can rule against you on that.

Type **Accept**. The window says "You accepted Becket's warranty claim: your shop signed that the warranty was not met, and the adjudicator can rule against you on that."

### Run 15. The adjudicator's window: the case

```
Show me the case.
```

**Expect:**

- "deal <8 characters>, the battery warranty: disputed by Becket"
- "Ruled without a person: Sparrow Refurb stated in its own signed record that the battery warranty was not met. Against Sparrow Refurb. …"
- Both sides answered with their own book.
- "Sparrow Refurb's own signed delivery record: 1 used laptop, battery at 91%"
- "Sent to both parties; each enters it in its own records."

**In Sparrow's window:** "the adjudicator's ruling on deal <8 characters> entered in your records".

### Shut down and reset

Do [RUNBOOK.md, "Shut down and reset"](RUNBOOK.md#shut-down-and-reset-after-run-16), in a terminal that has step 2's line.

## Variant: Sparrow's owner says no

At Run 10, type **No**, or don't answer.

**Expect:**

- **In Sparrow's window:** "Your shop declined the counter, signed; your offer stands." No counter or agreement is sent.
- **In Becket's window**, at Run 11: "Sparrow Refurb declined your counter, signed. Its offer still stands: price (msat) 8,490; delivery (days) 3; warranty (days) 30; battery at least (%) 85; returns (days) 30."

To go on, either accept that offer as it stands ("Accept Sparrow Refurb's offer."), or counter again as in Run 9. Sparrow's terms file allows three rounds.

## Variant: Sparrow's owner does not accept the claim

At Run 14, type **Don't accept**. The window says "You did not accept Becket's warranty claim: nothing was signed, and the case needs a person." Nothing is ruled without a person. At Run 15, the case says it needs a person.
