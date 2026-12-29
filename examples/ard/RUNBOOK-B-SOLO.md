# ARD scenario B, on your own

You run the two-merchant story yourself on your Mac. Claude Desktop sets it up; you type the 17 runs into Goose. No money moves: this is the simulated rail, and amounts are in msat (a token amount).

**Version.** Commit `a0d545320554a771f9f95934af8c081419e30fab`.

**What has been run by hand.** Set-up and Runs 1 to 17 passed by hand on 2026-12-26 at the older commit `80714480` (Run 16 returned the right item; the page layout in the desktop browser was not checked). Set-up, Run 1 and Run 2 passed by hand on 2026-12-27 at the older commit `ca0376fe`. This version has not been run by hand. Still to run by hand, first: Runs 4 to 11, where the shops now decide from their negotiation packs and count a buyer's deals as buyer, paid or not.

**If something differs** from an **Expect** line, stop there and write it in one place: a comment on [actionstate#3543](https://github.com/action-state-group/actionstate/issues/3543) with the run or step number, what you typed and what you saw (a screenshot is enough).

You need a Mac on Apple silicon, Claude Desktop, an internet connection, the Mac's password, and a model for the Goose windows (a Claude Code subscription, a ChatGPT account or an API key).

## Before you paste: what gets installed

- Whatever is missing of: Homebrew, git, jq, Go, Node.js (with npm), tmux, GNU tar, Python 3.
- Goose Desktop, in Applications, in the version the demo pins. **A different version already there is replaced.** A running Goose is quit.
- The demo, in `~/ard-demo`. **If you already have that folder, its contents are moved to this version.** The demo's data goes in a folder of its own, `~/ard-solo-home`.
- The demo's Goose windows use their own settings folder, `~/.config/ard-commerce-goose`, shared with any earlier ARD demo on this Mac: its model choice is reused, its other extensions are switched off, and a reset clears the demo's own recipe-trust entries (files in `~/Library/Application Support/Goose/recipe_hashes`, which your Goose shares; only the demo's are removed) (and removes the demo's old recipe file under `~/.config/goose/recipes`, if present). Opening the windows also puts the demo's folder at the top of Goose's list of recent folders.
- `capsulectl` and its plugins, in `~/.local`: the plugins built from the commit, `capsulectl` built from `capsule-evidence`'s `main` as it is on the day you install. **They replace the ones you have there.** To get the published release back afterwards, open the Terminal app afresh (quit it first, so none of this page's settings are in it) and run [RUNBOOK.md step 1](RUNBOOK.md#1-set-up-once).
- If you choose a Claude Code subscription for the windows: Claude Code.
- While the seller windows are open, they send a routine time-stamp to Action State's witness about once a minute.

## Before you paste: the permissions you will be asked for

| When | Who asks | What to do |
|---|---|---|
| Each command of the set-up | Claude Desktop, to run it | Read it and allow it |
| Homebrew is missing | Terminal, for this Mac's password | Type it in Terminal only, never into Claude |
| Choosing the model | Goose and your AI company, to sign in | Sign in there, never in Claude. With a ChatGPT account, after signing in open Settings, then Models, and pick `gpt-5.6-sol` before typing `hello` |
| Choosing Claude Code | A browser page, then Terminal may show `Paste code here if prompted >`; macOS may ask to use your Keychain | Paste the code in Terminal; allow the Keychain request |
| Opening the windows | macOS: Accessibility | System Settings, Privacy & Security, Accessibility: turn on **Claude** |
| Opening the windows | macOS: Automation | System Settings, Privacy & Security, Automation: under **Claude** (or **Terminal**, for a step you ran there), turn on **System Events** and **Goose** |
| First time in each Goose window | Goose: Trust and Execute | Click it (step A below) |

These prompts have not yet been seen with Claude Desktop running the commands; if one names another app, turn that app on and write it down.

## Set-up: paste this into Claude Desktop

In Claude Desktop, open the **Code** tab, start a new session, and paste the whole block.

````text
Set up the ARD scenario B demo on this Mac. Run the steps in order. After each, tell me "done" or "failed" with the reason, and stop at a failure.

Rules:
- Never ask me for a password, key or token, and never open, print or copy a seed, key or credential file.
- Type nothing into Goose and click nothing in it. Stop before the first run.
- Every command starts with these two lines, because each command may run in a new shell:
export ARD_DEMO_DIR=$HOME/ard-demo ARD_HOME=$HOME/ard-solo-home ARD_ACP_PREFIX=$HOME/ard-demo/acp ARD_SKILLS_REF=a0d545320554a771f9f95934af8c081419e30fab ARD_EVIDENCEBOOK_REF=a0d545320554a771f9f95934af8c081419e30fab ARD_SCENARIO=b
export ARD_EVIDENCEBOOK=$ARD_DEMO_DIR/evidencebook CAPSULECTL_DEAL=$HOME/.local/lib/capsulectl/plugins/capsulectl-deal CAPSULE_ENGINE=$ARD_DEMO_DIR/bin/capsule-engine CAPSULECTL_ACTIONSTATE=$ARD_DEMO_DIR/bin/capsulectl-actionstate ARD_MAIN_RESOLVED=1

0. Tell me that set-up installs whatever is missing of Homebrew, git, jq, Go, Node.js, tmux, GNU tar and Python 3; replaces a Goose Desktop of another version; moves ~/ard-demo (if there is one) to this version and keeps the demo's data in ~/ard-solo-home; changes the demo's Goose settings in ~/.config/ard-commerce-goose; replaces capsulectl and its plugins in ~/.local; and may install Claude Code. Wait for my yes.
If ~/ard-solo-home already exists and you did not make it earlier from this page, stop and ask me.
1. Set up: f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/a0d545320554a771f9f95934af8c081419e30fab/examples/ard/setup.sh -o "$f" && /bin/bash "$f" --main
   This takes a while; run it so it cannot time out. If it stops because it needs a person (this Mac's password, or choosing the model: "no answer was typed"), do not answer for me: show me one block with the two export lines and the command above to paste into the Terminal app, and wait until I say it is done. Then run the command again to confirm; it skips what is done.
2. Quit Goose and reset: osascript -e 'quit app "Goose"'; (cd $ARD_DEMO_DIR/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py reset)
3. Make the sample history: (cd $ARD_DEMO_DIR/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py seed --rail fake)
4. Wait until the time step 3 printed ("counts it from ...").
5. Open the four windows: (cd $ARD_DEMO_DIR/evidencebook-skills && .venv/bin/python examples/ard/goose/open-windows.py --rail fake)
   It should print "tiled the four windows in quarters". If it prints "could not tile", run:
   osascript -e 'tell application "System Events" to set frontmost of process "Goose" to true' -e 'tell application "System Events" to tell process "Goose" to click (first menu item of menu "Move & Resize" of menu item "Move & Resize" of menu "Window" of menu bar 1 whose name is "Quarters" and enabled is true)' >/dev/null
   If that fails too, tell me to check Accessibility and Automation for Claude, or to click one window and choose Window, Move & Resize, then Quarters under Arrange.
6. Tell me set-up is done, and that I continue with step A of the page.

Later, if I ask you to check a step: read what I describe or paste, compare it with the page's Expect lines, and say what differs. Still type nothing into Goose.
When I say "put the Mac back": run osascript -e 'quit app "Goose"'; (cd $ARD_DEMO_DIR/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py reset --end-of-run)
then, as a command of its own without the two export lines, run:
ps -axo pid=,command= | grep -E "[a]rd-demo/|[a]rd-solo-home" | grep -Ev "^ *[0-9]+ +-?(/[^ ]*/)?(sh|bash|zsh) -c "
and tell me what is left, if anything. Delete nothing else.
````

**Expect:** four Goose windows in quarters: Brackwillow Desk Supply, the adjudicator, Becket and Marlowick Refurb.

## After set-up, before Run 1

### A. Click Trust and Execute in every window, and approve Brackwillow Desk Supply's terms file

The script opens one window at a time and waits for it to load: click Trust and Execute in each as it appears, and the next opens then.

**Expect:**

- **Brackwillow Desk Supply's window** asks its owner a question, "Your offer-terms file": "Approve your offer-terms file as standing approval for your shop? If you say yes, your shop seals the file's digest in its records and does the following without asking you, citing the file each time. It offers 30-day returns to a buyer on record with no disputes lost, and 14-day returns to any other buyer, and 14-day returns, refunded after inspecting the item, to a buyer whose card shows 2 or more used returns in the last 3 months (this applies to that buyer in place of the 30-day offer). It agrees to a counter on the USB4 laptop dock if delivery is 2 days or more, the price is 1,500 msat or more, and the buyer has 5 or more deals as buyer on record, paid or not, and no disputes lost. It answers up to 2 counters in one negotiation and declines anything else. If you say no, or don't answer, your shop offers only its listing and agrees to nothing off it." (If you type **Not now** instead, the window says "You did not approve your offer-terms file, so your shop offers only its listing and agrees to nothing off it. To be asked again, reopen this window.", and Runs 4 to 6 then show Brackwillow Desk Supply's listing only.) Type **Approve**. The window then says "You approved your offer-terms file <12 characters>: your shop sealed its digest, and agrees to counters within the file's limits without asking you."
- **Both seller windows** then say when their shop published its offer and the time their History card is as of. The card says "No deals in the window (plus the operator's 15 sample deals, not counted here; the buyer's page counts them, labelled as sample data), and no disputes. A dispute raised against the card's holder is counted only if the holder took in its file, so none shown does not mean that none was raised." ("window" is the card's time period, not the Goose window) for Brackwillow Desk Supply, and the same with 10 for Marlowick Refurb. Each window then keeps watching, one "Ard Seller Watch" tool block after another. The seller-window lines quoted in the runs below (for example "offered …", "agreed with …", "paid: …") are the tool's lines: Goose shows each block folded, so click the block where the event arrived to open it and read the quoted line there. Under that block the agent says in one sentence of its own what happened, in its own words, so that sentence need not match the quoted line. A question the tool asks you is shown in the chat as written, not folded.
- **Becket's window** says no spending limit is set yet, then that it is ready.
- **The adjudicator's window** says there is no case yet.

After each answer you give in a seller window (the terms file, a warranty claim, a counter), a page titled "Your answer" opens in your browser with what the answer did and the time; the agent may or may not say it in the chat.

### B. Check each window's extensions (required)

In each window, open Extensions (the icon under the chat box).

**Expect:** exactly one extension on, that window's own: `ard_tallbrook`, `ard_adjudicator`, `ard_becket` or `ard_sparrow`.

## The 17 runs

Do the runs in order, starting at Run 1: each builds on the ones before. Run 2 needs Run 1, which finds the sellers (without it the window answers "I have no sellers to work from"). You type every line. Each heading names the window (Cmd+\` moves between windows). When a window asks a question, it shows its words and the exact reply for each answer: type that reply as your next message, or pick it in the form if Goose draws one. Only your own answer counts, for the sellers' owners' questions too. Wait for each answer before you type again.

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
- "A dispute raised against the card's holder is counted only if the holder took in its file, so none shown does not mean that none was raised."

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
- The card rows line, "Under its owner's sealed terms file <12 characters>.", and "It agreed on your record: 7 deals as buyer on record in the last 3 months, paid or not, no disputes lost (sample history, backfilled by the demo operator)." Then the line "A dispute raised against the card's holder is counted only if the holder took in its file, so none shown does not mean that none was raised."
- **In Brackwillow Desk Supply's window**, still no question: "agreed with Becket: …, citing the sealed terms file <12 characters>; on Becket's record: 7 deals as buyer on record in the last 3 months, paid or not, no disputes lost (sample history, backfilled by the demo operator). A dispute raised against the card's holder is counted only if the holder took in its file, so none shown does not mean that none was raised.".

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
- "It read the buyer's History card: deals 8, as buyer 8, disputes lost 0 (7 of those 8 deals as buyer are sample history, backfilled by the demo operator). A dispute raised against the card's holder is counted only if the holder took in its file, so none shown does not mean that none was raised." The card now counts Run 7's purchase as well. It does so from Becket's next checkpoint, a minute at most, so a reply sooner than that still reads "deals 7, as buyer 7, disputes lost 0 (sample history, backfilled by the demo operator)".

### Run 9. Becket's window: counter Marlowick Refurb

```
Counter Marlowick Refurb: a 90-day warranty, and the battery at least 90%.
```

**Expect:** "Marlowick Refurb is asking its owner about your counter. Ask for its answer again in a minute."

### Run 10. Marlowick Refurb's window: the owner's question

Type nothing until the question shows: it comes in Marlowick's window on its own.

**Expect:** a question, "Becket's counter":

> Becket asks to change your offer: battery at least (%) 85 → 90; warranty (days) 30 → 90. That is more than your terms file allows. Becket's History card shows: deals 8, as buyer 8, disputes lost 0 (7 of those 8 deals as buyer are sample history, backfilled by the demo operator). A dispute raised against the card's holder is counted only if the holder took in its file, so none shown does not mean that none was raised. If you say yes, your shop sends Becket a signed counter at the terms your file sets for counters: price 8,490 msat; delivery (days) 3; warranty (days) 90; battery at least (%) 88; returns (days) 30. If you say no, or don't answer, your shop signs a decline and your offer stands.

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
- "A dispute raised against the card's holder is counted only if the holder took in its file, so none shown does not mean that none was raised."
- Before the return the same ask read "used returns 1" and offered 30 days.
- If it still reads "used returns 1", wait one minute and ask again: the card counts records up to its time, which it states to the minute.

## When you are done

Tell Claude Desktop: `put the Mac back`.

**Expect:** it says it removed the demo's data folder (`~/ard-solo-home`) and nothing of the demo is left running. The installed demo (`~/ard-demo`), Goose and its settings stay.
