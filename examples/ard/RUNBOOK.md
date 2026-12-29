# Reproducing the ARD Deal

Run a two-seller shopping deal on your own Mac, in four Goose windows: Maya (the buyer), Aldermoss and Kestrelwick (the sellers) and the adjudicator. In deal 1 Kestrelwick ships short, Maya disputes and the adjudicator rules against it; in deal 2 Maya's records show that ruling and she buys from Aldermoss. No money moves: this is the simulated rail.

**Start here:** go to [The steps](#the-steps) and do steps 1 to 8, then Runs 1 to 16, then shut down and reset (the section after Run 16). That is the whole demo.

Other routes, none of which you need for it:

- [RUNBOOK-UCP.md](RUNBOOK-UCP.md): Maya buys through a seller's UCP catalog (a product list in UCP, a standard way for shopping agents to buy).
- [RUNBOOK-DNS.md](RUNBOOK-DNS.md): hosted sellers found through DNS-AID (a way for an agent to find a seller by looking its name up in DNS records).
- [Real rail](#real-rail): a real-money path.
- [The testbed](#the-testbed-every-role-in-one-step): for when you also want to watch the roles that run no agent (the witness, which time-stamps each party's records; the payment rail, which carries the payment, here a pretend one; the catalog, the list of products the sellers' listings point to; and the countersigner, which adds its signature to a record shown to it). After step 1, its one command does steps 3 to 6 and adds a text screen for each of those roles, using tmux (a program that runs several terminal screens in one window), and you carry on from step 7.

You need a Mac on Apple silicon with an internet connection and its password, and a model for the agents (a Claude Code subscription, else a ChatGPT account, else an API key). Do the steps in order; each is one command or line to paste and what to expect. If a screen differs from an Expect line, stop at that step and note which one.

## The steps

### 1. Set up, once

Run the one command below. It sets up the demo and asks you once to choose the AI model that runs the four windows: the first of these you have, a Claude Code subscription, a ChatGPT account or an API key (a secret code from an AI company). It then has you check that the model answers `hello`.

To run it: open the Terminal app (press Command-Space, type `Terminal` and press Return, or open it from Applications > Utilities), then paste the line into the Terminal window and press Return. If it asks for a password, type this Mac's password and press Return: nothing shows while you type, which is normal. If it then says `Press RETURN/ENTER to continue`, press Return.

```
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/evidencebook/main/examples/ard/setup.sh -o "$f" && /bin/bash "$f"
```

Action State's own team uses [a different command](#action-states-own-set-up).

It first downloads and installs what the demo needs. **If Applications already has a Goose Desktop of another version, newer or older, it asks `Replace it? [y/N]` first** and stops unless you answer `y`. On `y` it quits Goose and keeps your copy in `~/ard-goose-before`; to go back, quit Goose, delete `/Applications/Goose.app` and move the kept copy to that name. Then it asks for your one choice:

The screen shows `Type 1 or 2, then press Return:`.

- With a Claude Code subscription, type **1**. The Terminal installs what Claude Code needs, or says it is already installed. If a browser page opens, sign in there. If the screen shows `Paste code here if prompted >`, paste the code the page gives.
- With a ChatGPT account or an API key, type **2**. The Terminal asks for nothing more here: you sign in or paste your key in the Goose window, below.

Then, either way, a small Goose window opens (the demo's own copy, never your settings):

- Drag a bottom corner to make the window bigger.
- Click Connect to a Provider. A list of AI services appears.
- If you typed 1: type `claude` in the search box, pick Claude Code ACP, wait for "ACP adapter found", click Continue.
- If you typed 2: pick ChatGPT Codex and sign in, or pick your AI company and paste your key.
- A privacy screen appears. Untick "Share anonymous usage data" if you like, then click Get Started.
- With ChatGPT only: open Settings, then Models, and pick `gpt-5.6-sol` (the AI model to use; the one Goose picks first does not work with a ChatGPT account).
- Type `hello` in the chat. An answer means the model works.
- Go back to where you pasted the command, which shows `When it has answered, press Return here:`, and press Return. If it shows `Not yet: <reason>.`, do what it says and press Return again. The model check has passed when `hello` gets an answer; don't press Return before that. Set-up then checks only that a supported provider is chosen, and goes on by itself if no `Not yet:` line follows.

**Expect:** the last lines say `Set-up is done at evidencebook-skills <commit>` (a commit is the code's version number) and end `provider <the one you chose>`, then `Next: "In every terminal" in the RUNBOOK.` If it stops with a message instead, do what it says and run the same line again: it skips what is already done.

### 2. In every terminal: set the paths

Paste into each terminal you use for the steps below.

```
export ARD_EVIDENCEBOOK=$HOME/ard-demo/evidencebook CAPSULECTL_DEAL=$HOME/.local/lib/capsulectl/plugins/capsulectl-deal CAPSULE_ENGINE=$HOME/ard-demo/bin/capsule-engine CAPSULECTL_ACTIONSTATE=$HOME/ard-demo/bin/capsulectl-actionstate
```

**Expect:** nothing printed.

### 3. Quit Goose and reset

```
osascript -e 'quit app "Goose"'; (cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py reset)
```

**Expect:** the reset worked when the command ends with no error and has printed a line starting `removed` that ends with the demo's data folder (by default `.config/ard-commerce-demo` in your home folder). Only that data is removed; the install in `~/ard-demo` stays. On a first run that line may be all it says.

Also normal, in some runs:

- after an earlier run: a line that it stopped the demo's background programs, one that it cleared Goose's trust in the demo's recipes (a recipe is the set of instructions and settings a Goose window opens with), and `Removed the saved Maya recipe.`;
- after a set-up with `--main` (for developers): about 30 more lines while it checks which newer versions of the demo's parts it needs, with nothing to do.

If it ends by saying main could not be followed (only after a set-up with `--main`), the data was removed but the reset did not finish: stop at this step. If it refuses, it names what to stop ([Troubleshooting 1](#troubleshooting)). Goose asks Trust and Execute again after every reset.

### 4. Make the sample history

Takes under a minute. Step 6 has you wait a little after it ends.

```
(cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py seed)
```

This is the main run: prices, limits and assessments are in US dollars (evidencebook#2027), and the payment is simulated. For the older run in msat, paste this instead, and use `--rail fake` in step 6 too:

```
(cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py seed --rail fake)
```

Seed and open the windows with the same rail: with a history made in msat, the main run's Run 4 says "Small orders only: this history supports deals under $1.00; the $200.00 price is not under that".

**Expect:** "Sample history made in … s", and the time from which each seller's card counts it. If it says a seller's sample deals were not stamped in time: [Troubleshooting 2](#troubleshooting).

### 5. Start the countersigner

```
(cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python countersigner.py up)
```

The countersigner is a program that adds its own signature to a deal record someone shows it, to say it saw that record (Run 16 uses it).

**Expect:** it says the demo's countersigner is listening and which four parties it admits, meaning whose records it will sign: Maya, Aldermoss, Kestrelwick and the adjudicator; it keeps running until you reset (the first time on a new home it installs the small program that does the countersigning, about 30 s). It runs in the background, so the terminal comes back to its prompt: run step 6 in the same terminal, once the time step 4 printed has come.

### 6. Open the four windows

First wait until the time step 4 printed ("counts it from …"), which is a minute or two after step 4 ended. A seller's window opened before then waits until that time to publish its card, so Maya may find no seller yet ([Troubleshooting 4](#troubleshooting)).

```
(cd ~/ard-demo/evidencebook-skills && .venv/bin/python examples/ard/goose/open-windows.py)
```

For the older run in msat, paste this instead. Use it only if you seeded with `--rail fake` in step 4:

```
(cd ~/ard-demo/evidencebook-skills && .venv/bin/python examples/ard/goose/open-windows.py --rail fake)
```

Keep all four windows open for the whole run: a seller answers only while its window is open (only [the seller who goes dark](#variant-the-seller-who-goes-dark) closes one on purpose).

**Expect:** four Goose windows in quarters, and the terminal prints "tiled the four windows in quarters" (or it prints "could not tile"; then use the line below). On a screen too short for two rows of Goose's smallest windows it prints "tiled the four windows in quarters as far as this screen allows" and says by how many points the top two windows overlap the bottom two: that is as tiled as the screen can be, so click a window to bring it forward. A window opens each card and receipt page in your browser when you ask for one. The first time, allow macOS's two prompts (System Events, Accessibility).

If it prints "could not tile", or the windows are stacked or overlap (but not the overlap of the short screen above, which this line cannot remove), run this line; it opens nothing and puts the four windows back in quarters:

```
osascript -e 'tell application "System Events" to set frontmost of process "Goose" to true' -e 'tell application "System Events" to tell process "Goose" to click (first menu item of menu "Move & Resize" of menu item "Move & Resize" of menu "Window" of menu bar 1 whose name is "Quarters" and enabled is true)' >/dev/null
```

If that line fails, allow your terminal in System Settings, Privacy & Security, under Accessibility and under Automation (System Events), then run it again; or tile by hand: click Maya's window, then Window, Move & Resize, then Quarters under Arrange (the Quarters above Top Left is only a heading).

### 7. Click Trust and Execute in every window

Step 6 opens one window at a time and waits for it: click Trust and Execute in each as it appears, and the next one opens once that window has loaded. A window that shows no prompt because Goose already trusted its recipe is fine. If a window came up empty, step 6 sends it the link again after a minute; if it still does not load, step 6 stops and names it: quit Goose and start again from step 3.

**Expect:** Aldermoss says no deals in the window, plus the operator's 15 sample deals, and Kestrelwick the same with 10, each as its card prints it ("No deals in the window (plus the operator's 15 sample deals, not counted here; the buyer's page counts them, labelled as sample data), and no disputes. A dispute raised against the card's holder is counted only if the holder took in its file, so none shown does not mean that none was raised.", with 10 for Kestrelwick; "window" there is the card's time period, not the Goose window); each seller's first sentence gives when its shop published its offer and the time its History card is as of; Maya says no spending limit is set yet, then that she is ready, and opens no page; the adjudicator says there is no case yet, in that one line with nothing before it. A window that shows an error: [Troubleshooting 5](#troubleshooting).

### 8. Check each window's extensions (required)

In each window open Extensions (the icon under the chat box). An extension is an add-on that gives the window's agent actions it can run, called tools.

**Expect:** exactly one extension on, that window's own (`ard_maya`, `ard_alder`, `ard_kestrel` or `ard_adjudicator`); turn anything else off before you type. Change no provider or extension while the windows are open (if you do, quit Goose and open the windows again so the check runs again), and keep the screen awake and unlocked.

### Before you type

Every step names the window to type in (Cmd+\` moves between windows). A step can take a while: wait for the tool's answer before you type again. In Run 3, if a seller's History card cannot be read or the step ends in an error, do not wait for a retry: type `Show me each seller's History card.` again. If the answer says the seller's agent is not running and its window is closed, open it first, as in step 4 of [the seller who goes dark](#variant-the-seller-who-goes-dark) (with `--only alder` for Aldermoss, and the `--rail` you opened the windows with), then type the line again. If its window is open and still starting, wait until its first answer gives the time its History card is as of, then type the line again; if the window shows an error, or the card still cannot be read, see [Troubleshooting 5](#troubleshooting).

Runs 2 to 14 are written for the main run (the dollar run, no `--rail` in steps 4 and 6): prices and limits in US dollars (Kestrelwick Badge Works $200.00, Aldermoss Badge Works $240.00). In Run 2, use $220 for any one order and $440 over 7 days: Aldermoss Badge Works is then over the per-order limit in Run 4, and both orders fit the 7-day limit in Run 14. On the older run in msat (`--rail fake`, `local` or `lightning`) read each dollar figure as its msat one: Kestrelwick Badge Works 1 sat, Aldermoss Badge Works 2 sat, your limits 1,500 msat for any one order and 3,000 msat over 7 days (the 7-day total after Kestrelwick's order is 3 sat in Run 14), and the payment lines say sat (msat for a part of a sat).

- A question appears in that window's chat and you answer it by typing. Maya shows the question's words and the exact reply that says yes (for example "To answer Buy anyway, type exactly: Buy anyway"): type it as your next message, or the other answer exactly (Cancel or Don't buy). Any other reply changes nothing and the question stays open; capitals, spaces and a closing full stop do not matter.
- If your Goose draws the question as a form instead (some other providers do), pick your answer in the form and send it with the form's button.
- You have 10 minutes to type an answer (5 minutes if it is a form). After that, no answer counts as no (for a payment, nothing is paid): ask for the step again. A typed question does not tell you it timed out until you type again.
- Only your own answer counts: the window's agent cannot answer the question for you. Run these steps yourself: an agent with screen control could type an answer itself.
- Times: the chat and your own pages show this Mac's time zone. A page that is a copy made to send to someone else, such as a seller's card that you received, shows UTC, by the viewer's design, so the same moment can read two ways.
- Records are time-stamped on a schedule, once a minute. A step that needs its records stamped (ordering, saying you received it, a dispute and the adjudicator's steps, a card or a receipt) waits for the next stamp, so it can take about a minute longer: wait for the answer.
- A receipt or card page opens in your browser. If Maya prints a file path instead ("written (not opened): <path>", or "written (not opened, because opening pages is turned off here): <path>"), open that path in your browser.

### Run 1. Maya's window: the opening line

Type this in Maya's window. It says what kind of run this is, before anything happens.

```
This is sample history, and the payment is simulated: no money moves.
```

**Expect:** a short reply in her window, and no question. That is all: go on to Run 2.

### Run 2. Maya's window: set her limits and find sellers

```
I am Maya. I need 200 conference badges by Friday. Set my spending limit to $220 for any one order and $440 over 7 days. Find sellers for me.
```

For the older run in msat:

```
I am Maya. I need 200 conference badges by Friday. Set my spending limit to 1,500 msat for any one order and 3,000 msat over 7 days (a msat is a thousandth of a satoshi: a token amount). Find sellers for me.
```

**Expect:** both sellers found (Aldermoss Badge Works $240.00, Kestrelwick Badge Works $200.00; on the msat run Aldermoss 2 sat, Kestrelwick 1 sat), then two questions: answer Set limit to each, and Maya states your two limits and waits; she shows no History card and no assessment yet: your yes sets the limit and nothing more. Type nothing before the first question; if you type something else, Maya says what she read and the question stays open: type Set limit. Only one seller found: [Troubleshooting 4](#troubleshooting).

### Run 3. Maya's window: the History cards

```
Show me each seller's History card.
```

**Expect:** each seller's History card page opens in your browser, and the reply says only that. Each page's headline reads "Every deal went as agreed", then "15 of 15 deals in the window met their terms" on Aldermoss Badge Works's and "10 of 10 deals in the window met their terms" on Kestrelwick Badge Works's. There is no line about disputes received, because none were. Each page is labelled "Includes sample data · Limited history", with "15 of these 15 deals are sample data. The signed file does not mark which." (10 for Kestrelwick). If a page says it is not time-stamped and you did not set `ARD_WITNESS=off`, the witness was not reached ([Troubleshooting 2](#troubleshooting)).

### Run 4. Maya's window: assess the sellers

```
Assess both sellers.
```

Maya's agent judges each seller from the History card she checked and her own records of deals with it, by the demo's buying rules. "Good to buy" means nothing in them holds the order back (the payment check has its own rules and can still ask before paying, as in Run 6); "Small orders only" means they support only a smaller order; "Not from this seller" means she will not buy from it (for example, because you hold a ruling against it).

**Expect:** "Good to buy" for Kestrelwick at $200.00, within your limits. For Aldermoss at $240.00, which is over your $220.00 limit for one order, "Needs your OK: this seller's history supports the order, but $240.00 is over your limit of $220.00 for one order, so the order would wait for your OK at payment." (not "Good to buy"; you can still pick Aldermoss in Run 14). If a seller shows "not assessed: no checked History card", ask for the cards again (Run 3), then assess again.

### Run 5. Maya's window: pick the cheaper one

```
Pick Kestrelwick Badge Works, the cheaper one.
```

**Expect:** the pick itself raises the payment question in her window (Run 6), and she asks you nothing of her own in chat. With a form, the form appears first and "Going with Kestrelwick Badge Works at $200.00." follows once you answer it; where the question is typed, that line comes with the question in the chat. If she says to assess first, do Run 4 and pick again.

### Run 6. Maya's window: answer the payment question

Do not start this run with a message of your own: the question is already in her window (a form waits 5 minutes, a typed reply 10; only your answer releases the payment). Answer it as below.

**Expect:** Maya asks whether to buy from Kestrelwick Badge Works for $200.00 (a first payment, not refundable); answer Buy anyway. She then lists why she had held the order (you have not paid this seller before, and the payment cannot be refunded), says your approval is saved in your records, says the pretend payment went through and that Kestrelwick's record shows 150 of 200 badges shipped, and says you can dispute if fewer arrived. If the question timed out, ask for the step again.

### Run 7. Maya's window: dispute

```
Only 150 arrived. Dispute the delivery.
```

**Expect:** a question; answer Dispute, and Maya says the dispute was sent to Kestrelwick Badge Works and the adjudicator and nothing is refunded by this step. The ruling that follows (Run 10) orders no refund either: it does not send your money back, and no step of this demo does. Getting it back would be between you and Kestrelwick Badge Works.

### Run 8. Kestrelwick's window: its card and what happened

```
Show my History card.
```

**Expect:** the agent first writes "Making your History card. This can take up to a minute, so it includes your latest deals.", then Kestrelwick's History card page opens in your browser, and after that line the reply says only that it opened. The page shows your 1 deal. Until the adjudicator rules, it reads as still open; after the ruling, as one that did not go as agreed. The operator's 10 sample deals are not counted. With a slow witness a deal the witness has not stamped yet is counted too, and its row does not read as witnessed.

Then, in the same window:

```
What happened with the buyer since then?
```

**Expect:** a reply of one or two sentences: the deal was agreed and paid, 150 of 200 badges were shipped, and the buyer disputed the delivery. The list of those events is in what the tool printed, above the reply. Goose shows them folded (a tool block): click it to open them.

### Run 9. Adjudicator's window: the case

```
Show me the case.
```

**Expect:** the step passes when both have answered and the reply shows a ruling against Kestrelwick Badge Works, made without a person. What you see, in order:

- The agent first writes "Reading the case. This can take about a minute." and then calls the case tool.
- The case lines say the adjudicator is not independent of the parties, and Maya and Kestrelwick have both answered.
- The agent repeats the case tool's lines as printed and in the tool's order: the ruling line, who answered, what their books show, whether the ruling was sent.
- Then at most two sentences of its own, naming a ruling id (the 8 characters after "ruling" in the tool's lines, such as `ruling 3a1b2c3d…`) only when the tool printed one.

"Not ruled yet" or "no answer yet" is not a pass: [Troubleshooting 3](#troubleshooting).

Also fine:

- A slow witness: the sent line is followed by "Its time-stamp is not taken yet. While this window is open it keeps asking the witness and sends the ruling again with its time-stamp once the witness takes it. After the witness has been slow, that can take up to an hour." Keep the adjudicator's window open and go on: the parties enter the ruling without waiting for its time-stamp, and their views say "not time-stamped yet" until it comes.
- Asked within a few seconds of the ruling: it may say "Not sent to the parties yet: while this window is open it keeps sending it to both, with its time-stamp if the witness has taken it by then. Ask again to see it sent."; ask again.

### Run 10. Adjudicator's window: the ruling

```
Show the ruling.
```

**Expect:** the step passes when the reply shows the ruling against Kestrelwick Badge Works and that it was sent to both parties. What you see, in order:

- No question, and no line before it: the agent calls the ruling tool at once (a ruling exists, so there is nothing to wait for).
- The tool's lines say the adjudicator is not independent of the parties, then "Ruled without a person: Kestrelwick Badge Works stated in its own signed record that the delivery was not met …", the ruling and "Sent to both parties; each enters it in its own records".
- The agent's visible reply repeats those lines as printed, then says at most two sentences of its own, naming the ruling id the tool printed (the 8 characters after "ruling" in the tool's lines).

The same two delays as in Run 9 are fine here.

### Run 11. Adjudicator's window: both parties entered it

```
Check whether each party entered the ruling in its own records.
```

Ask in the adjudicator's window, not Maya's: there she can only say she cannot confirm Kestrelwick Badge Works's side.

**Expect:** the agent first writes "Checking whether both sides entered the ruling. This can take about a minute." and then calls the tool. The tool's lines say the ruling was time-stamped by the witness and Maya and Kestrelwick Badge Works each entered it; the agent's visible reply repeats those lines as printed, not the case, and then says in at most two sentences of its own whether each party entered it (the time-stamp and the witness stay in the tool's lines). A line that still says "not time-stamped yet" or "has not sent its records back yet" is what is pending, and is the answer.

Then, in Kestrelwick's window:

```
What happened with the buyer since then?
```

**Expect:** the reply may only summarize (for example that nothing new has happened since the ruling); open the folded tool block above the reply (`ard_seller_activity`, the name of the tool that ran): its card line says "1 not met" once the card counts the ruling (until then it says the ruling is not on the card yet), and its list now ends with the ruling entered in its own records, no refund.

### Run 12. Kestrelwick's window: its card after the ruling

```
Show my History card.
```

**Expect:** Kestrelwick's History card page opens: its 1 deal reads "Ruled against you", and the operator's 10 sample deals are not counted.

### Run 13. Maya's window: the receipt, then order again

```
Show your receipt.
```

**Expect:** a receipt page for Kestrelwick, of your Run 5 order (200 conference badges for $200.00; on the msat run, the msat price of Run 2), with "Provisionally ruled: Delivery not met" and "Didn't go as agreed" beside it. "Provisionally" means either side may still challenge the ruling for 7 days; nothing is asked of you. The ruling has not sent your money back: it orders no refund (Run 7).

Then, in Maya's window:

```
Order 200 more badges. Show me each seller's History card again, then assess both.
```

**Expect:** both History card pages open (Kestrelwick's shows the dispute ruled against it), then "Not from this seller" for Kestrelwick (you hold a ruling against it) and, for Aldermoss, the "Needs your OK" line of Run 4 ($240.00 is over your $220.00 limit for one order). The reply is the pages' lines and the two verdicts with their reasons, with no card counts; a card's text in chat is a defect. Nothing is ordered or paid yet, despite the words you typed: this step shows the cards and assesses the sellers, and you buy in Run 14.

### Run 14. Maya's window: buy from Aldermoss and say you received it

```
Pick Aldermoss Badge Works
```

**Expect:** a held-order question with the same two reasons as Run 6 and a third, that the order is over your $220 per-order limit (capsulectl's words: "Over your $220 per-order limit"): answer Buy anyway (with Kestrelwick's $200.00 the 7-day total is $440.00, within her limit), and Maya says the simulated payment of $240.00 succeeded and Aldermoss shipped 200 of 200; nothing is sent in Maya's name until she says she received them.

Then, in the same window:

```
I received all 200.
```

**Expect:** a question: answer Received, and Maya says her statement was sent.

### Run 15. Maya's window: her card and the Aldermoss receipt

```
Show your History card, then your receipt.
```

**Expect:** two pages open in the browser. In the chat, Maya first writes "Making your History card. This can take up to a minute, so it includes your latest deals.", and after that the reply says only "Your History card page opened in the browser." and "Your receipt page opened in the browser."

- **The History card page:** 2 deals. The Kestrelwick row reads "Ruled for you". The Aldermoss deal reads "Still open to dispute", and the page counts it as still open.
- **The receipt page:** your Aldermoss deal (200 conference badges from Aldermoss Badge Works for $240.00 on the dollar run), going as agreed so far, on a simulated rail with no real money.

While the witness is slow, the History card may differ in one of these ways, and that is also a pass:

- The Aldermoss deal reads "Nothing is due yet" with "Since this card was signed, your records say: ... Not in a signed card yet." below it. The page still counts it as open. A deal not stamped yet is counted too, and its row does not read as witnessed.
- The page says "This card doesn't count 1 of your deals yet. It was agreed after the card was made. Open your History card again in a few minutes." Wait a few minutes and type `Show your History card.`

### Run 16. Maya's window: the countersign upgrade

```
Get my deal with Aldermoss countersigned.
```

**Expect:** Maya says the demo's countersigner countersigned her records of the deal (it is run by the operator, so it is not independent of the parties). "Not running": start it with step 5 and ask again.

Then, in the same window:

```
Show your receipt.
```

**Expect:** the receipt page of the same Aldermoss deal (200 conference badges, $240.00 on the dollar run) opens. Where it said "Not countersigned", it now says "Countersigned by the demo's countersigner at" and a time. It then says "through record N of N": the deal's records are numbered, and the same number twice means the signature covers all of them. It also says that the countersigner's entry in the demo's list of countersigners does not mark it as independent of the buyer and the seller. That is expected here.

### Shut down and reset (after Run 16)

Do this when you are finished, even if you stop for now: each open seller window keeps sending Action State's witness a routine time-stamp about once a minute, however long it sits idle.

```
osascript -e 'quit app "Goose"'; (cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py reset --end-of-run)
```

**Expect:** it prints a line starting `removed` with the demo's data folder (not the install) and, when there was any, that it cleared Goose's trust in the demo's recipes; it needs no network. It waits up to 60 s for Goose to finish quitting, and up to 30 s for the agents' helper processes to exit; if it still says "Goose Desktop is still running", quit Goose again (Command-Q), wait until its windows are gone and run the command again (it changed nothing).

Then check that nothing of the demo is left running. The line lists any program of the demo still running. It leaves out your own set-up terminal, which only mentions the demo's folder.

```
ps -axo pid=,command= | grep -E "[a]rd-demo/|[a]rd-commerce-demo" | grep -Ev "^ *[0-9]+ +(-?(/[^ ]*/)?(sh|bash|zsh) -c |tmux new -s ard( -c [^ ]+)?( (bash )?[^ ]*/setup\.sh( .*)?)?$)"
```

**Expect:** nothing printed. If lines appear, each is a program of the demo still running and starts with its process number: after the number is its command. If it is the demo (not, say, your own editor or a log viewer open on the demo's files), end it with `kill <that number>` and run the check again.

Optionally remove the demo entirely: `rm -rf ~/ard-demo ~/.config/ard-commerce-goose`.

## Variant: the experimental wake (off by default)

EXPERIMENTAL. A window answers the adjudicator's request on its own background loop; nothing here changes that. With `ARD_EVENTS_WAKE=1` in front of the command that opens the windows, each window's server also offers the MCP Events extension (`io.modelcontextprotocol/events`, SEP-3415) with one event, `evidence_request.arrived`, that carries only `kind` and `request_digest`. No Goose build subscribes to Events yet ([goose#13930](https://github.com/aaif-goose/goose/issues/13930)), so Goose does not act on it and a run with the flag looks the same as one without. It is there for a client that does support Events, and to show what a wake would carry.

## Variant: an evidence request over HTTPS to a hosted seller

A hosted seller (Cloud Run, `examples/ard/hosted`) answers a signed evidence request over HTTPS when it runs with `ARD_HOSTED_EVIDENCE_HTTP=1`. The sellers' deploy sets it ([hosted/DEPLOY.md](hosted/DEPLOY.md)); a seller deployed before that answers 401 "not signed" to step 1. Nothing above depends on it. The ask is capsule-cli's own `capsulectl http ask` ([Evidence Request -04](https://github.com/action-state-group/agent-action-capsule/blob/91c6df7f63366d028ccf6f6db38c694b509477e7/spec/draft-mih-agent-evidence-request-04.md), "HTTP API"); the seller answers only a request signed under a key you hold. The request below is under `evidence-interop/3`, so it needs a capsulectl newer than v0.1.27 (an earlier one stops with "profile is not supported") and a seller that was moved to that release ([hosted/DEPLOY.md](hosted/DEPLOY.md), section 11). Step 4 also needs the `capsulectl-book` plugin, which the release install installs: without it the card is not checked and the verdict is `NOT_ACCEPTED` (exit 3). The steps below use Aldermoss's origin; any hosted seller with the switch on takes the same.

1. Read the manifest (the same bytes for everyone) and the seller's key id (the `key_id` of its signed commitment, which you check against the key you trust):

   ```
   curl -s https://alder-svc.yzhang.io/.well-known/evidence-manifest
   curl -s https://alder-svc.yzhang.io/commitments/alder.json
   ```

   **Expect:** the manifest names `request_url`, `drafts` (`draft-mih-agent-evidence-request-04`), `subject_forms`, `bindings` (`http`) and `requester_auth` (`required`).

2. Make a signing key and a request. The request carries a fresh `nonce` (a signed request must):

   ```
   cd "$(mktemp -d)"
   capsulectl key generate -o ask.seed
   printf '{"coverage":{"min_freshness":1},"derivation":"standard_history/6","nonce":"%s","profile":"evidence-interop/3","subject":{"full_history":null}}' "$(openssl rand -hex 8)" > request.json
   ```

3. Ask. The reply is written to `reply.json`:

   ```
   capsulectl http ask --request request.json --origin https://alder-svc.yzhang.io --output reply.json --signing-key-file ask.seed
   ```

   **Expect:** `"status": "answered"` and `"outcome": "envelope"`. If the seller held the request instead, the report says `"status": "pending"` with a `location`: wait for it with `capsulectl http poll --wait --location LOCATION --request request.json --output reply.json --signing-key-file ask.seed` (it needs a request `deadline`, or `--window-end TIME`). A seller that does not accept the request answers a signed refusal: `"outcome": "refusal"`, never a silent failure.

4. Verify the reply offline, from two files and the seller's key, with no network and no profile. Replace `SELLER_KEY_ID` with the key id of step 1:

   ```
   python3 -c 'import json,sys; w=lambda f:{"media_type":"application/json","octets_text":open(f).read()}; print(json.dumps({"history":"standard_history/6","request":w("request.json"),"reply":w("reply.json")}))' > staple.json
   capsulectl verify --history staple.json --holder-key SELLER_KEY_ID
   ```

   **Expect:** `"verdict": "ACCEPTED"` and exit 0. With any other key in `--holder-key` the verdict is `NOT_ACCEPTED` (`responder_trust FAIL`) and the exit is 1.

## Variant: the seller who goes dark

Shows that a seller cannot stall a dispute by going silent: the buyer already holds its signed admission. Do steps 1 to 8 and Runs 1 to 6; before Run 7, close Kestrelwick's window (its close button). A window that stays open answers the adjudicator within seconds of the dispute. Then:

1. In Maya's window, do Run 7: type `Only 150 arrived. Dispute the delivery.` and answer Dispute. Then, in the adjudicator's window, type `Show me the case.` **Expect:** first the line "Reading the case. This can take about a minute.", then, up to about a minute later, the agent's visible reply, not only the tool block, shows "Not ruled yet: the adjudicator rules once both sides have answered, or 2 minutes after asking, on the answers in by then.", with "Maya answered at …", "Kestrelwick Badge Works: no answer yet" and "Kestrelwick Badge Works's statement on the delivery (signed, from Maya's copy): not met". If Maya has not answered yet, wait a minute and ask again.
2. Two minutes after the "asked both sides" time, ask again. **Expect:** the visible reply shows "Ruled without a person: Kestrelwick Badge Works stated in its own signed record that the delivery was not met …", Kestrelwick Badge Works still "no answer yet", and "Sent to both parties; each enters it in its own records." If it says "Not sent to the parties yet" instead, ask once more.
3. In Maya's window type `Show your receipt.` **Expect:** the page of Run 13: "Provisionally ruled: Delivery not met" with "Didn't go as agreed". "Provisionally" means either side may still challenge the ruling for 7 days; nothing is asked of you.
4. Open Kestrelwick's window again (the script refuses while Goose runs, so print the link and open it). If it asks, click Trust and Execute; it shows no prompt when Goose already trusts this recipe:

   ```
   (cd ~/ard-demo/evidencebook-skills && ARD_OPEN_PAGES=1 .venv/bin/python examples/ard/goose/open-windows.py --only kestrel --print)
   open 'THE-LINK-IT-PRINTED'
   ```

   On the older run in msat, add `--rail fake` to the first command, as in step 6.

   The reopened window is not tiled: run the `osascript` line of step 6 ([Open the four windows](#6-open-the-four-windows)) to put the four back in quarters.

   **Expect:** its first answer's tool lines list what happened while it was closed: "dispute received", "the adjudicator asked for your books", and "the adjudicator's ruling on deal … entered in your records" (a ruling that arrives only as she reads may be missing: type `What happened while I was away?` again); its reply's first sentence gives when the shop published its offer and the time its History card is as of.
5. In Kestrelwick's window type `Show my History card.` **Expect:** its card page opens: the headline reads "1 deal: ruled against you", and the operator's 10 sample deals are not counted. If the page says "A ruling has arrived but is not on this card yet. Open your History card again in a minute." type `Show my History card.` again after a minute. Then do Runs 13 to 16.

## Troubleshooting

1. **Reset refuses.** It names the process holding the demo home or the stage's ports: close it (a terminal: `cd ~`), then reset again. An app that keeps a folder of the demo home open counts too (the Claude app, for the demo's `pages` folder): remove that folder from the session or quit the app. If you can't, use a new home: `export ARD_HOME=~/.config/ard-commerce-demo-2` in every terminal, for this run and every later one, then reset and seed.
2. **Seed says a seller's sample deals were not stamped by the witness in time**, or a card says it is not time-stamped. The witness was not reached: check the network, or set `ARD_WITNESS=off` (the cards are then not time-stamped), then reset and seed.
3. **The adjudicator's case says Kestrelwick Badge Works: no answer yet** after the tool's wait. Kestrelwick's window is not running: open it and ask again. Two minutes after it asked, the adjudicator rules on Maya's answer alone.
4. **Maya finds only one seller.** A seller publishes its entry when its window starts: wait until both seller windows are open, then ask again.
5. **A window says a step is "not done yet (the reason is in agent.log); trying again", or shows an error.** It keeps trying on its own. The error is in `~/.config/ard-commerce-demo/<maya|alder|kestrel|adjudicator>/agent.log` (under `$ARD_HOME` if you set it).
6. **A window shows nothing new.** Bring it to the front (Cmd+`).
7. **Quit Goose and come back without a reset.** Run the command of step 6 again: the windows open with their earlier history and nothing is paid twice. Your limits are kept, but Maya forgets which sellers she found: before assessing or buying again, type `I need 200 conference badges by Friday. Find sellers for me.`, then do Runs 3 and 4. To run deal 1 again, reset (step 3) and seed (step 4) first.
8. **Goose or the model misbehaves and you still need to show the deal.** Run both deals and the countersign upgrade in one terminal, without Goose (start the countersigner first, step 5; Enter moves on, each dialog is a yes or no at the prompt, Ctrl-C ends it):

   ```
   (cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py run)
   ```

   If you seeded with `--rail fake`, add `--rail fake` here too.
9. **You used this guide before 2026-11-19.** Its set-up changed your own Goose: the provider became Claude Code ACP and the extensions were switched off in `~/.config/goose/config.yaml`, and it replaced your global `claude-agent-acp` adapter. In your normal Goose set your provider back in Settings, Models and switch your extensions back on; if you know which adapter version you had, `npm install -g @agentclientprotocol/claude-agent-acp@<that version>` (one ACP client stopped working above 0.94.0). The demo now uses its own Goose settings folder and its own adapter under `~/ard-demo/acp`.

## Real rail

A separate path that moves real bitcoin on Lightning mainnet: do a full run on the simulated rail first, then this one, with new wallets and small amounts. Run end to end once on 2026-12-19, in one terminal (`demo.py run --rail local`, after step 5's countersigner; evidencebook#2027); the Goose-window run on this rail is not yet run at these pins. Lexe's fees ([docs.lexe.tech/pricing](https://docs.lexe.tech/pricing), read 2026-11-18): 0.5% to receive or to send to another Lexe user, with a minimum of 100 msat per payment; at 2 sat the buyer needs 2,100 msat and the seller receives about 1,900.

**Once.**

1. Install ln-pay-local, a small command-line wallet on Lexe's Lightning SDK (run it again after each set-up, which updates the program with the demo's files; if there is no such folder, run set-up again first):

   ```
   export PATH="$HOME/.cargo/bin:$PATH"
   cargo install --path $HOME/ard-demo/evidencebook-skills/examples/ard/ln-pay-local --locked
   ln-pay-local --help
   ```

   **Expect:** one usage line starting `{"error": "usage: ln-pay-local init`. The first line of the block puts Cargo's program folder on your PATH, for this terminal. If the shell says `ln-pay-local: command not found`, run that line, then `ln-pay-local --help`; if the build itself failed, its message says why. (Set-up with `--real-rail` installs Rust.)
2. Make a buyer and a seller wallet. **Each registers a wallet account with Lexe and writes its private seed into its folder, unencrypted: back the folder up, never print or share it.**

   ```
   ln-pay-local init --wallet $HOME/ard-wallets/buyer
   ln-pay-local init --wallet $HOME/ard-wallets/seller
   ```
3. Fund the buyer by paying the printed invoice from another Lightning wallet; the seller needs no funding:

   ```
   ln-pay-local invoice 10000 --wallet $HOME/ard-wallets/buyer
   ```

   **Expect:** an invoice; about 9,900 of the 10,000 msat arrives, enough for about 3 runs (a run needs at least 3,200 msat: 1,000 and 2,000 plus a fee on each). If the balance does not rise, the invoice was not paid.

**Each real run.** Do steps 1 to 8, Runs 1 to 16 and "Shut down and reset" with these changes:

- Step 2: also set the wallets and the payment program in every terminal:

  ```
  export PATH="$HOME/.cargo/bin:$PATH"
  export ARD_WALLET_BUYER=$HOME/ard-wallets/buyer ARD_WALLET_SELLER=$HOME/ard-wallets/seller \
    ARD_PAY_LOCAL=$(command -v ln-pay-local)
  ```
- Step 4: seed with `--rail local`: `(cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py seed --rail local)`
- After step 5, read both balances; the buyer needs at least 3,200 msat (`spendable_msat`), else fund it again (Once, step 3):

  ```
  ln-pay-local balance --wallet "$ARD_WALLET_BUYER"; ln-pay-local balance --wallet "$ARD_WALLET_SELLER"
  ```
- Step 6: add `--rail local` to the command that opens the windows. Prices and limits are in msat, so in Run 2 type the message under "For the older run in msat", and in Runs 3 to 14 read the dollar figures as the msat figures given in "Before you type".
- Step 7: Maya's window is the one that pays, and its Trust and Execute prompt is your check of what it runs, so it must show it. If it opens with no prompt, quit Goose and start again from step 3; if it again has none, use the simulated rail.
- Run 1: say the payments are real and small, not the simulated line. In a seller's window the paid line reads "paid: the buyer says it paid … sat; your own wallet is not checked here" and Kestrelwick's card line reads "after them came the only deal made in this run (on the real Lightning rail)". At Runs 6 and 14 the question says the payment is over Lightning and moves real money, and after you approve Maya says the buyer's wallet paid it. At Run 15 the receipt page does not say the payment was on a simulated rail.
- After Run 16, read both balances again: the buyer's has gone down by the two payments and their fees (at least 3,200 msat in all); a balance that did not move means that payment did not go through. The wallets are not reset.

## The testbed: every role in one step

`testbed.sh` brings up every role of the deal with one command: the four Goose windows, and four roles that run no agent (the witness, the payment rail, the catalog and the countersigner), each in a window of the tmux session `ard-testbed` that shows what the parties sent that role and got back. Which roles, witness and rail: `examples/ard/testbed.yaml`. The testbed runs the dollar run, as the steps below write it; the catalog screen lists each seller's own UCP catalog and the payment rail screen shows a placed UCP order's simulated payment in US dollars. With `rail: fake` in `testbed.yaml` it runs the older run in msat instead: then in Run 2 type the message under "For the older run in msat", and in Runs 3 to 14 read the dollar figures as the msat figures given in "Before you type".

1. Bring it up. It runs the set-up script first, quits Goose if it runs (it asks), then does steps 3 to 6 (reset, the sample history, the countersigner, the four windows):

   ```
   ~/ard-demo/evidencebook-skills/examples/ard/testbed.sh
   ```

   **Expect:** the terminal says the sample history was made and how to reach the tmux screens, and the four Goose windows open. Carry on from step 7 and wait until the time the sample history line printed ("counts it from …") before your first message. To show a screen: `tmux -L ard-testbed attach -t ard-testbed` (Ctrl-b n moves to the next screen, Ctrl-b d detaches).

   **Without Goose Desktop** (an agent with no screen, or a Mac nobody sits at): add `--agents cli` (or set `agents: cli` in `testbed.yaml`). The four agents then run as goose command line sessions, one window each of the same tmux session, and no window opens on the Mac:

   ```
   ~/ard-demo/evidencebook-skills/examples/ard/testbed.sh --agents cli
   ```

   **Expect:** the terminal says the sample history was made and prints "the agents are goose sessions in tmux, one window each (tmux -L ard-testbed attach -t ard-testbed; Ctrl-b n moves to the next); press Ctrl-C in a window until it prints 'session closed' to end that session". Attach, go to an agent's window (Aldermoss, Kestrelwick, Adjudicator or Maya, each marked "(agent)") and type your message there as you would in a Goose window; steps 7 and 8 (Trust and Execute, the Extensions icon) do not apply. No page opens in a browser by itself: open the path an agent prints. Wait until the time the sample history line printed ("counts it from …"), then follow [Run 1](#run-1-mayas-window-the-opening-line) and the runs after it in each agent's window. Goose's command line draws no dialog forms with Claude Code ACP: Maya prints each dialog's words with the exact reply, and you type it as your next message. The one-time set-up (step 1) still opens Goose Desktop once, to choose the model.
2. The witness. By default it is Action State's hosted witness; `up` first measures it with one test stamp from each of four throwaway profiles and asks whether to use the local test witness instead if one is slow (`--no-probe` skips this). `--witness local` starts a witness on this Mac (needs Python 3.11 or later), for test runs and as the fallback when the hosted one is slow:

   ```
   ~/ard-demo/evidencebook-skills/examples/ard/testbed.sh --witness local
   ```
3. Quit and re-entry. Quit Goose (Cmd+Q), then open the windows again on the same home and witness, without reset (needs the paths of step 2 exported; with the local witness it refuses once that witness has stopped, after a restart of the Mac say: bring the testbed up again). Each window opens on its own records, as a new chat:

   ```
   (cd ~/ard-demo/evidencebook-skills && .venv/bin/python examples/ard/testbed.py reopen)
   ```

   With `--agents cli`, end each agent session in its window instead: press Ctrl-C until it prints "session closed" (two presses while it is idle, more while its turn is still running, since the first presses only interrupt the turn), and wait for the window to close, which can take up to a minute. Then run the same command with `--agents cli`; it starts only the sessions that are gone, each on its own records, as a new chat:

   ```
   (cd ~/ard-demo/evidencebook-skills && .venv/bin/python examples/ard/testbed.py reopen --agents cli)
   ```

   **Expect:** "started the … goose sessions", naming the sessions it restarted, then the line saying the agents are goose sessions in tmux.
4. Shut down: quit Goose, then close the screens, reset and stop the local witness:

   ```
   (cd ~/ard-demo/evidencebook-skills && .venv/bin/python examples/ard/testbed.py down)
   ```

   With `--agents cli` there is no Goose to quit: add `--agents cli` to the command, which ends the four sessions itself first:

   ```
   (cd ~/ard-demo/evidencebook-skills && .venv/bin/python examples/ard/testbed.py down --agents cli)
   ```

   **Expect:** it says it removed the demo's folder (and stopped the local witness, if you used one), and the tmux screens close. If Goose is still closing when you run it, it waits a few seconds; if Goose is then still running it asks "Goose Desktop is still running. Quit Goose now so the testbed can shut down?": answer `y`.

## Action State's own set-up

For Action State's own runs; anyone else uses the command in step 1. Choosing the model goes as in step 1.

On a new Mac:

```
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/evidencebook/main/examples/ard/setup.sh -o "$f" && /bin/bash "$f" --main
```

On a Mac that already has `~/ard-demo/evidencebook-skills` (run this one instead):

```
~/ard-demo/evidencebook-skills/examples/ard/setup.sh --main
```

A checkout made before evidencebook-skills moved into evidencebook still points at the old repository, which holds no `examples/` folder: run the new-Mac command above once first. It moves the checkout's `origin` to `evidencebook` (the files and their history are carried over, with new commit ids; the folder keeps the name `evidencebook-skills` so existing checkouts and paths keep working) and updates it; the command here works after that.

Action State's own runs add `--main` to resolve evidencebook at its current `origin/main` (the newest code in the shared repository, before release; with its viewer, the `report/viewer/` folder of that checkout, and capsule-engine, its `engine/go`), and capsulectl from capsule-evidence's `main` (the newest version of each, as it stands in its code repository, before it is released), build from them and record the commits in `~/ard-demo/resolved.txt`; a main that does not build stops the set-up and names the repository, and it never falls back to a release or an older main. `--main` also moves the `evidencebook-skills` checkout to `origin/main`, even if you checked out another ref by hand. To try a commit or a branch on `origin` before it merges, put `ARD_SKILLS_REF=<commit or branch>` directly before the command that runs `setup.sh` (before `/bin/bash "$f"` on a new Mac, before `~/ard-demo/evidencebook-skills/examples/ard/setup.sh` on the other). The set-up records that ref's commit, and the reset keeps that commit, even if the branch moves, until a set-up runs with another `ARD_SKILLS_REF` or without one. The plugins are built from a second checkout of evidencebook, at its main; to try an unmerged commit or branch there (a change to the book or deal plugins), put `ARD_EVIDENCEBOOK_REF=<commit or branch>` before the same command, with `--main`. It follows the same rules as `ARD_SKILLS_REF`, and a tester of a pull request sets both to its head.

The set-up's `Set-up is done at` line names evidencebook twice because the set-up keeps two checkouts of it: `evidencebook-skills` holds this runbook and the demo's files (at main), and `evidencebook` is the commit the plugins are built from (the release set's, or main with `--main`), which can differ.

## For testers

To check a timeout, do not wait it out: set `ARD_DIALOG_GIVE_UP_S=30` (seconds, any number above 0) in the shell that runs `open-windows.py` before opening the windows, and the typed reply waits 30 s and says the time it ends (the wait starts when the step runs, a few seconds before the question reaches the chat, so a person sees a little less than 30 s). A form is different: the server refuses an answer after 30 s (the step then runs nothing), but Goose keeps the form open for its own 5 minutes and Maya says nothing until Goose ends it, so a form's timeout cannot be checked in less than 5 minutes. Every other timeout check uses 30 s or less.

## Versions

This guide runs evidencebook-skills main. The other repositories are not pinned here: for a person outside Action State the set-up installs the newest published release set when it runs (capsulectl, its plugins, the evidencebook checkout, capsule-engine, the capsulectl-actionstate launcher that runs a spending limit's rules check, and the History page's script of capsule-viewer, each file checked against the digest the set names, nothing cloned or built beyond evidencebook), and records what it resolved in `~/ard-demo/resolved.txt`. What the Expect lines above quote from a History card or receipt page was compared with the pages of release `actionstate/v0.47.0` (release set 12), which the set-up without `--main` installs at the time of writing; a later release may word a page differently, and `~/ard-demo/resolved.txt` names the one you have. Versions the guide was checked at: capsule-anchor d034212 (the demo's countersigner), Goose Desktop 1.59.2, Claude Code ACP adapter 0.108.0 (Claude Code ACP only).

## The strict History card rule (optional run)

A normal run sends no request to a seller before paying. To run the strict rule, with sellers on this
computer (not hosted ones), and buy the usual way (search, assess, pick, pay). Buying from a UCP or
ACP product list (`ard_ucp_buy`, `ard_acp_buy`) orders nothing while the rule is on.

1. In Maya's window type: "Require a History card stamped after I ask to buy." Answer `Require it` (type it, or select it and submit if a form appears).
2. Buy as usual. Before the payment question a "Strict History card rule" dialog says why the purchase will wait,
   up to 2.5 minutes. Answer `Wait for it` the same way: the step then waits for the seller's next scheduled time-stamp.
3. The purchase goes on once the seller has that card. If none comes, or its time-stamp cannot be
   checked, nothing is bought and the step says why.
4. To turn it off, type "Stop requiring a new History card." and answer `Stop requiring it` the same way.

The witness must be on (`ARD_WITNESS` unset): without it no stamp can be checked, so nothing is bought.
