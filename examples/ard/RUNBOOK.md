# Reproducing the ARD Deal

This guide runs a two-seller shopping deal on your own Mac, in four Goose windows (Goose is a desktop app for chatting with an AI agent): one buyer agent, two seller agents and the adjudicator's assistant. The buyer finds the sellers through ARD (here a local stand-in registry where sellers list themselves) and reads their signed History cards (each seller's record of its past deals). In the first deal the cheaper seller ships short, the buyer disputes, and the adjudicator rules against the seller. In the second deal the seller's card and the buyer's own records show that ruling, and the buyer buys from the other seller. The simulated rail is the default; the real rail is a separate section, "Real rail".

**You need:** a Mac on Apple silicon with an internet connection and its password, and a model for the agents: a Claude Code subscription if you have one (nothing to paste), otherwise a ChatGPT account or an API key (details under "What you need"). One set-up script installs everything else.

**Eight words you will meet:**

- *capsulectl*: the command-line tool that seals each deal's records and checks them.
- *witness*: an outside service that stamps the time your records existed, so any later change to them would show.
- *countersigner*: a service that adds its own signature to the buyer's copy of a deal's records.
- *ACP* (Agent Client Protocol): the connection that lets Goose use your Claude Code subscription.
- *msat*: the demo's unit for amounts, a thousandth of a satoshi; a satoshi is a hundred-millionth of a bitcoin. At about $59,000 per bitcoin on 2026-11-29, 1,000 msat is about 0.06 US cents, so every amount in this guide is a tiny test-size amount, under one US cent. On the simulated rail no money moves; on the real rail these tiny amounts are real. Their worth moves with bitcoin's price and is not a quote.
- *DNS-AID*: a way for a seller to publish, in the internet's ordinary name records (DNS, the address book that turns a domain name into where to find it), that its agent exists and where it answers. Maya's agent looks up a domain name and finds the sellers that way.
- *MCP endpoint*: the address where a seller's agent answers other agents' requests (MCP is a standard way for agents to call tools). In this run it is on your own Mac.
- *pins*: the exact versions of the third-party software this guide was checked with, which the set-up script installs; Action State's own pieces (capsulectl, evidencebook, capsule-engine) are the latest published releases, resolved when it runs.

You do not need to read the versions to run the demo: they are in "Versions used" below, for anyone checking what this guide was run against. What has been run by hand at capsulectl v0.1.3 (if `~/ard-demo/resolved.txt` names a newer release, the Expect lines were not checked at it): both deals on 2026-11-28, typed step by step into the same four agents in Goose's command-line version (a terminal, with no windows), on the simulated rail, without the set-up script and without opening a page in a browser. What has not: the Goose Desktop windows themselves, the set-up script, the browser pages and the real rail. If you use the windows, expect the steps and answers below to read the same, but the window layout, the Trust prompts and the answer forms were described from the code and earlier runs, not seen at these versions: if a screen differs from a line below, stop at that step and note which one. The known differences are listed under "Versions used".

<details>
<summary>Versions used (the pins, what the set-up resolves, and the last hand runs; skip them to run the demo)</summary>

This guide runs evidencebook-skills main. The other repositories are not pinned here (evidencebook-skills#513): for a person outside Action State the set-up installs the latest published capsulectl release when it runs, capsule-cli vX.Y.Z and evidencebook capsulectl/vX.Y.Z (the newest version both have published; each binary's version output is checked against the commit its tag names), checks out evidencebook at that release's commit (the demo's code reads that checkout) and builds capsule-engine at its latest go/vX.Y.Z tag; it prints what it resolved and records it in `~/ard-demo/resolved.txt` · capsule-viewer: the receipt page is drawn by capsulectl with the capsule-viewer receipt package its release carries, and the History page vendors capsule-viewer's 0.28.1 script (Action State's own runs, `--main`, use capsule-viewer's main for both pages and record its commit; evidencebook-skills#525) · capsule-anchor e117b23 (main with capsule-anchor#123, which accepts the withheld copy capsulectl writes; the hosted witness runs v0.1.4), started on this Mac as the demo's countersigner by `countersigner.py up`, which installs it in its own environment under the demo home (evidencebook-skills#383) · Goose Desktop 1.59.2 · Claude Code ACP adapter 0.108.0 (only with Claude Code ACP) · real rail: ln-pay-local 4b936bb. **The third-party versions on this line (capsule-anchor, Goose Desktop, the ACP adapter, ln-pay-local) are the ones this guide was checked at**: the set-up commands below use the same ones, and a test checks that they agree.

Status, v0.1.3, hand run (evidencebook-skills#504): run on 2026-11-28 at evidencebook-skills 503582c with capsulectl v0.1.3 (capsule-cli 5db6adb, evidencebook af2a845, the receipt page on capsule-viewer 1e67f4fa; the History page on capsule-viewer 0.28.1) by Ethan's agent in four goose CLI 1.59.2 sessions (maya, alder, kestrel, adjudicator) with the demo's recipes and locked adapter (Claude Code ACP 0.108.0; simulated rail; Action State's hosted witness; the demo's countersigner started by `countersigner.py up`). Each step's text and each typed reply (Set limit, Buy anyway, Dispute, Received) was typed into its session one at a time with tmux send-keys and the screen was read before the next step, so this is an interactive hand run in the goose command line, not a script. Ran: Before each run steps 1 and 2 (reset, seed, the countersigner), steps 1 to 16 (Maya's tool list at step 8 and Alder's, which showed only their own `ard_` tools and ToolSearch), the receipt pages of steps 13, 15 and 16 (written by `ard_open_receipt_page`'s code and drawn in headless Chrome, not opened in a browser), the quit and re-entry of all four sessions on the same home (each seller's events rebuilt from its own records with "window opened again", Kestrel's ruling line and "11 deals · you fell short on 1", the adjudicator's case with its ruling, Maya's card at "2 deals" with nothing paid twice), and the shutdown reset. Steps 6 and 14 read alike: each held-order card ends "Why I'm asking: your rules ask for your OK on this; first time dealing with this seller.", Alder's included (evidencebook-skills#503). The adjudicator ruled 7 seconds after the dispute with no dialog (steps 9 and 10), Maya's card at step 15 read "2 deals · you fell short on none · 2 still open to dispute", step 13's second assessment read Kestrel "NO" and Alder "GO", and step 16 read "Countersigned by the demo's countersigner at …, through record 3 of 3" with COUNTERSIGNED, the Countersignatures section and ladder rung 11 PASS agreeing. Differences from the Expect lines, each filed (steps 13, 15 and 16 now quote the page as drawn, evidencebook-skills#506): the receipt pages' top line adds "This file carries no witness receipt, so this page did not check it itself." to a real time-stamp (evidencebook-skills#505); the page's own sections differ from step 15's description (no "What happened, step by step", "The verifier" in place of capsulectl, 3 top-level records beside 4 steps, a "Not final yet" chip; evidencebook-skills#506), and "Agreement: started" still sits beside "Ruled: Delivery not met" on step 13's page, which capsule-viewer#538 fixed after this pin; the Payment card reads "Recorded as settled" while another section says the page does not show or check a payment (evidencebook-skills#507); the sellers' windows answer about the seller in the third person (evidencebook-skills#456). Not like a person's run: the set-up script was not run (it installs into /Applications and ~/.local and ends in a Goose Desktop sign-in), so the pinned releases (capsulectl, the book and deal plugins, SHA256SUMS checked), the evidencebook checkout and capsule-engine came from the cache `scripts/check.sh` fills, Goose 1.59.2 and the adapter were unpacked into a scratch folder, and the environment (`GOOSE_PATH_ROOT`, `ARD_GOOSE_ROOT`, `GOOSE_SEARCH_PATHS`, `ARD_ACP_PREFIX`) was set by hand; a first attempt that lacked `ARD_GOOSE_ROOT` could not read typed replies and was discarded, and the run restarted from reset. Not run: Goose Desktop and its windows, Trust and Execute, tiling, the Extensions icon check (now Before each run step 6; the listing stood in for it; the adjudicator's own listing is not shown with Claude Code ACP), the real rail, scenario 3's closing and reopening of Kestrel's window, the spending-limit-over variant and the page opened in a browser; the ops DECISION log was not on this host, so the lines were judged against the wording the RUNBOOK quotes. Earlier at v0.1.3, a scripted run: run on 2026-11-28 at evidencebook-skills 19b9f54 with capsulectl v0.1.3 (capsule-cli 5db6adb, evidencebook af2a845, the receipt page on capsule-viewer 1e67f4fa; the History page on capsule-viewer 0.28.1) in goose CLI 1.59.2 sessions with the demo's recipes and locked adapter (Claude Code ACP; simulated rail; Action State's witness; the demo moved from v0.1.2 by this checkout's own `setup.sh --continue`, since the downloaded set-up script hands over to main). A script typed each step's text, including the typed replies (Set limit, Buy anyway, Dispute, Received), into the four sessions one after the other, each when the previous answer had stopped; the answers were read afterwards, not before the next step, so this is a scripted run, not an interactive hand run. Read afterwards against their Expect lines: Maya's answers at steps 1 to 16, the adjudicator's at steps 9 to 11 and Kestrel's card at step 12; all matched, apart from the known differences above that this run did not change (step 13's page "Agreement: started", capsule-viewer#538), with both sellers' windows open, so the adjudicator ruled seconds after the dispute. Step 16 on the page drawn headless from Maya's receipt for the Alder deal: the COUNTERSIGNED stamp, the Countersignatures section and the line beside the ladder read "Countersigned by the demo's countersigner at …, through record 3 of 3. Its directory entry does not list it as independent of the parties.", and the ladder's rung 11 reads PASS "3 of 3 records" (it read NOT_PRESENT on the earlier build, capsule-viewer#559). Not run in this pass: Goose Desktop, and a page opened in a browser. The History page now vendors capsule-viewer 0.28.1 (the viewer-drift check failed on 0.28.0 once 0.28.1 was released); the unit tests and the end-to-end run draw its card pages, not yet opened in Goose. Status, v0.1.2: run on 2026-11-28 at evidencebook-skills f682e64 with capsulectl v0.1.2 (capsule-cli 82d3283, evidencebook 0c6691b; evidencebook-skills#444) by Ethan's agent in goose CLI 1.59.2 sessions with the demo's recipes and locked adapter (Claude Code ACP, typed replies; simulated rail; Action State's witness): the set-up from the v0.1.1 releases moved to v0.1.2 and a rerun changed nothing; Before each run and steps 1 to 16 matched their Expect lines, with these known differences: on every witnessed receipt page (steps 13, 15 and 16) Action State's own witness reads "The directory entry for Action State's witness does not list it as independent of the parties.", which Steven's u655 rules out for our own witness (fixed since, #479, below), and the History card's "Signed by" line ended "The operator, Action State, also runs every party here, so the witness is not independent of the parties.", which the same ruling covers (fixed since, #485); at step 13 the Status card reads "Agreement: started" beside "Ruled: Delivery not met" (capsule-viewer#538); at step 14 the card's "Why I'm asking" leaves out "first time dealing with this seller", which step 6's has, though Maya never paid Alder before (evidencebook#1114); at step 15 Maya's card reads "2 deals, 0 didn't go as agreed, 2 not final yet" beside her final ruling (#455, fixed since in #462). Not run: Goose Desktop windows (no screen control in that run; Steven's parallel run is the Desktop pass), the real rail, and the quit and re-entry. The deal skill's ask with the check's approval_text (evidencebook#1039) is in v0.1.2; the demo's windows use their own dialogs, so this run does not exercise it. Step 8's card counts deals and disputes as of one checkpoint (evidencebook#1081); the card's own contradiction is fixed by evidencebook#1087, not in v0.1.2. Earlier: run by hand on 2026-11-25 on a Mac at evidencebook-skills cd33ab8, evidencebook 45eaceb and capsule-viewer d56da4d: steps 1 to 15 passed, then the re-entry (Goose quit and reopened, no reset). Changed since, not yet run by hand: every dialog is now a form in that party's own Goose window (with Claude Code ACP, a typed reply in Maya's chat), no longer a macOS dialog, and the sellers' macOS notifications are gone (#418); the 10-minute dialogs, local times, both agents' ruling and witness wording (#305); the buyer's agent asks before saying it received what it paid for (#306); a ruling the witness stamps late is sent again with its time (#308); this set-up (#311); the receipt page, capsulectl's own `deal report --html` (evidencebook#935, #951) on capsule-viewer bb8169bb (#310, #320); the History page on capsule-viewer 0.27.2, evidencebook 684dd44 and ln-pay-local 4b936bb (#320); the Python environment without capsule-viewer's Python package (#270); evidencebook 47a35cd (evidencebook#954: a repeat order to a seller Maya already paid no longer lists "No earlier payment to this merchant"); capsule-cli dcecbf5 and evidencebook 184fec5 (evidencebook#965: a witness that times out reads as slow, never as a consent ask; evidencebook#971: the receipt page on capsule-viewer 8fe749b); capsule-cli 16ec5bc and evidencebook 4c07d0f (evidencebook#972: Everyday Rules 0.3.10 and one witness delivery bounded by its deadline; evidencebook#974: the receipt page names its wording pack en/v1); evidencebook 625e344 (evidencebook#987: the receipt page in Steven's design, capsule-viewer#442; at this revision the receipt page was read by hand in a browser, drawn by the demo's own `deal report --html` call after a terminal run of both deals; Goose was not run); Maya's spending-limit lines in Sherlock2's words (#354); capsule-cli 052a8a6 and evidencebook 63f2d61 (capsule-cli#648 and #649, evidencebook#991 and #992: a checkpoint the witness refuses as not continuing the one it last accepted is sent once more, then re-anchored, so one refusal no longer leaves every later deal without a time-stamp and Maya's card counts both deals at step 15, evidencebook-skills#358; checked with the deal plugin's tests at that revision, Goose not run); Kestrel's ruling line with the witness time and "No refund", in Sherlock2's words (#360; checked by the end-to-end test against Kestrel's real `deal report`, Goose not run). Open: the windows open stacked, not tiled. New in evidencebook fdd97dd (evidencebook#1022), not yet run by hand in Goose: the receipt page after the upgrade (step 16); its terminal run (Run it, step 2, simulated rail) at evidencebook-skills cde76b3, evidencebook fdd97dd and capsule-viewer 9239b7d, with Maya's page then written by `ard_open_receipt_page`'s code and opened in Chrome, showed the countersign upgrade's line and COUNTERSIGNED as expected on 2026-11-26 (evidencebook-skills#410). New in #383 and in the testbed (#382), not yet run by hand: the testbed's countersigner screen and its `countersigner.py up` step; the demo's countersigner (`countersigner.py up`, Before each run step 2), the countersign upgrade after deal 2 (step 16) and the receipt's countersign line (step 15); evidencebook e5407dc (evidencebook#998: the withheld copy keeps a payment record's settlement leg) and capsule-anchor e117b23 (capsule-anchor#123: it accepts that copy). The spending-limit section (Everyday Rules as Maya's pinned rules checker on x-deal-v1, evidencebook#890) and the card shown under every payment dialog that pauses (Sherlock2's ruling on evidencebook#890) are new in #321: their dialog lines were captured with the real capsulectl-deal and capsule-engine on the simulated rail, not yet run by hand in Goose. New after Steven's hand run of 2026-11-26 at fc9f073 (#411 to #414), run by hand on 2026-11-27 at 98901d8 in Goose 1.59.2 sessions with the demo's recipes and locked adapter (Goose's command line, not its windows; the demo's own macOS dialogs, Set limit, Don't buy and Buy anyway included, clicked by the tester; simulated rail): Maya asks for the spending limit right after the search and her yes sets only the limit (step 2); Don't buy tells her the hold's own reasons and she offers to order again, never a higher limit (the spending-limit section, steps 3 and 4); she opens her Kestrel receipt as a page after the ruling, with the "Didn't go as agreed" seal (step 13). The set-up from the v0.1.1 releases (#436), with no source build, was run by hand on 2026-11-27 at evidencebook-skills 0ff2a99 on a Mac with an empty home folder (only step 8's model choice was copied from an earlier set-up): the one-line set-up reached "Set-up is done" and a rerun changed nothing; a Mac set up at the earlier pins moving to the release, and the run itself (Before each run onward) on the release, are not yet run by hand. New in #416: the adjudicator rules on its own with no Rule dialog, on Kestrel's own signed statement that its delivery was not met (steps 9 and 10). Run by hand on 2026-11-26 at ab2ec63, before #418 moved the party dialogs into Goose, in Goose 1.59.2 sessions with the demo's recipes and locked adapter (Goose's command line, not its windows; simulated rail; Action State's witness): steps 1 to 12 passed, and the ruling reached both parties 5 seconds after the dispute with no dialog; the adjudicator's session quit and reopened shows the same ruling and seals nothing again. Step 10 was run again by hand on 2026-11-27 with `Show the ruling.`, and steps 1 to 12 and the adjudicator's re-entry again at 02815c2 (goose command line, Claude Code ACP, #418's typed replies): the ruling came 7 seconds after the dispute with no dialog. At step 10 the agent quoted the ruling line word for word on one run and restated it as bullets on another, and it added a sentence or two past the skill's one-sentence limit. New in #446: the adjudicator's window shows only its tools' output (`ard_ruling` for the ruling; with Claude Code ACP, no text of the agent's), in plain lines rather than one line of JSON. Run by hand on 2026-11-27 at 3d31c4e in the goose CLI 1.59.2 with Claude Code ACP 0.108.0 through the demo's locked adapter (simulated rail, Action State's witness; the deal and the dispute made by the terminal run with the adjudicator's window closed): the window opened on "no case yet"; steps 9, 10 and 11, questions asking for the reason or about independence in the agent's own words, a reopened session and a resumed one each showed only the tools' lines, the not-independent line first; steps 9 and 10 and the independence question again at 67cf922, after the filter also dropped the agent's thinking, with the same result. Not run: Goose Desktop, and providers other than Claude Code ACP, where only the adjudicate-deal skill holds the agent to its tools' output. New in #448: the History page on capsule-viewer 0.28.0; on 2026-11-28, Alder's and Kestrel's card pages written by `ard_open_card_page`'s code after `demo.py seed` and drawn in headless Chrome, their disclosures opened, say the same as on 0.27.2 apart from their times, and How this was checked draws each check in its own box; not yet opened in Goose. New in #454: a seller Maya names herself ("Pick Kestrel Print, the cheaper one.") is sealed as her pick, so the card under her payment question no longer says "I picked …, not you" (a pick she leaves to the agent still does); on 2026-11-28 the terminal run (Run it, step 2, simulated rail, with her 3,000 msat limit sealed) showed both held orders' cards without it; not yet run by hand in Goose. New in #470: pages open only in a person's Goose Desktop windows (#465), not yet run by hand. New in #479: the demo's witness directory marks Action State's witness as its own (`own_witness`, Steven's u655), so a witnessed receipt page no longer says its directory entry does not list it as independent; on 2026-11-28 the terminal run (Fallbacks 2, simulated rail, Action State's witness) on capsulectl v0.1.2, with Maya's Kestrel and Alder receipt pages then written by `ard_open_receipt_page`'s code and drawn in headless Chrome, read "Time-stamped by Action State's witness at …, as capsulectl verify reported on your own book." with no such sentence; not yet opened in Goose. New in #455: a party's own History card counts its own side ("2 deals · you fell short on none · 2 still open to dispute", and "Your first 10 deals are sample history …" under a seller's own card), in Sherlock2's words, and a card read about a seller keeps its words; a ruling for Maya whose deal still has an open row ends "Your payment is still open to dispute, so this deal is too." Run by hand on 2026-11-28 at 4707db8 (on #457's ruling line and capsulectl v0.1.2) in the goose CLI 1.59.2 with Claude Code ACP 0.108.0 through the demo's locked adapter (simulated rail, a local witness): steps 1 to 12, 13's second order and assessment, 14 and 15, and Maya's session quit and reopened; Kestrel's card read "11 deals · you fell short on 1" and "Your first 10 deals …" at step 12, Maya's "2 deals · you fell short on none · 2 still open to dispute" with the ruled line ("The adjudicator ruled for you on Kestrel Print's own signed statement … Your payment is still open to dispute, so this deal is too.") under it at step 15 and after re-entry, and no own card said "not final yet"; the reopened session read the card without finding it contradictory. Not run: the card and receipt pages (step 13's page, `ard_open_card_page`), which open a browser, and Goose Desktop. Scenarios run by hand on 2026-11-28 at b494c51 (main's #486, which changes the ruled line's row wording, came after) with capsulectl v0.1.2 in goose CLI 1.59.2 sessions with the demo's recipes and locked adapter (Claude Code ACP, typed replies; simulated rail; Action State's witness; evidencebook-skills#484): scenario 3 (Kestrel's session ended before step 7; the adjudicator's case read "Kestrel Print: no answer yet" beside "Maya answered at …"; it ruled on Maya's answer alone 2 minutes 1 second after asking; Kestrel's session was started again on the same home and its first answer listed the dispute, the books sent and the ruling entered, then its card read "11 deals · you fell short on 1", after one first card that still read "you fell short on none", the step 8 lag), then steps 13 to 16 of scenario 1 on that run (Kestrel "NO", Alder "GO"; Maya's "2 deals · you fell short on none · 2 still open to dispute"; the countersign line at step 16, the page's COUNTERSIGNED stamp saying so while its Technical details still read "Countersigned: none" on v0.1.2 (capsule-viewer#518, fixed in v0.1.3, below), and the step 13 page's "Agreement: started", capsule-viewer#538, unchanged); scenario 2's steps 1 to 12 and step 13's receipt page on a second run (the second order of step 13 ran in the first run, above; both sides answered within seconds, the adjudicator ruled without a person, both parties entered the ruling, Kestrel's card "11 deals · you fell short on 1"). Not run for the Scenarios: Goose Desktop, so closing Kestrel's window and opening it again with `open-windows.py --only kestrel --print` (scenario 3, steps 1 and 5) are untested, and no page opened in a browser (the receipt pages were drawn headless). A first attempt at scenario 2 had Kestrel's and Alder's extensions fail to start within 30 seconds, because their windows were opened a minute after the seed instead of two.

</details>

## What you will see

Maya needs 200 conference badges by Friday, under 3,000 msat (under a fifth of a US cent; "msat" is explained in the words at the top). Two sellers offer them: Kestrel Print at 1,000 msat (about 0.06 US cents) and Alder Print Co. at 2,000 msat (about 0.12 US cents). Alder starts with 15 sample deals and Kestrel with 10, all held, and no disputes: a longer track record against half the price. Each seller's own file, `demo/ard/sellers/kestrel.yaml` and `alder.yaml`, names the product it offers and what it discloses to a buyer; the product's title and price are in the catalog stand-in, `demo/ard/catalog.yaml` (a stand-in for a store platform's product catalog, not a real store). Edit either, then reset and seed: the seller signs a new commitment from what it discloses, and its ARD entry lists the new offer and links its product in the catalog, which Maya's agent checks. The steps below quote today's values. Maya's budget stays 3,000 msat, and the story needs Kestrel to be the cheaper seller.

1. **Discovery.** Maya's agent looks the sellers up in DNS-AID records (with Infoblox's dns-aid client; "Discovery through DNS-AID" below), reads each seller's own entry at the MCP endpoint those records name and checks its signed commitment. With no network or no records it searches a local stand-in ARD registry instead, and says so.

2. **History cards.** Alder's card: 15 deals, every one went as agreed, no disputes; Kestrel's: 10 deals, the same. A card's signature shows who wrote the counts and that they are unchanged since; these are the seller's own counts.

3. **Deal 1.** Both sellers are "Good to buy"; Maya picks Kestrel, the cheaper one, and pays 1,000 msat (a dialog asks you first). Kestrel's own delivery record says 150 of 200 badges were shipped. Maya disputes the delivery.

4. **The adjudicator.** The adjudicator asks each side for its books, and each side's agent answers on its own: its own book and the copy it holds of the other side's. The adjudicator's window shows the case and Kestrel's own signed delivery record, which says 150 of 200 badges and states the delivery not met: Kestrel's own admission. The adjudicator rules against Kestrel on that record alone, with no person, under its published rules; nobody clicks to rule. The adjudicator is run by the operator, who also runs every party here, so it is not independent of them. Both parties enter the ruling in their own records.

5. **Deal 2.** Kestrel's card now counts 11 deals, 1 that didn't go as agreed, 1 dispute decided against it. Maya's own records hold the ruling, so her rules give Kestrel "Not from this seller" (NO). Alder is "Good to buy"; Maya buys from Alder, and Alder ships all 200.

6. **The countersign upgrade.** Maya asks for her deal with Alder to be countersigned. The demo's countersigner signs her own records of the deal (as digests with their seal times, and her own payments' details; never Alder's records), and her receipt then says so. The operator runs the countersigner and every party here, so it is not independent of them.

The registry, the seller sites and the 25 sample deals are local stand-ins, and the adjudicator runs on this Mac. Maya's deal files reach each seller over MCP (the seller's own endpoint, on this Mac); the adjudicator's files still go by a shared folder. The ARD search call, fetching each seller's entry, the signature checks, the assessment, every deal record (capsulectl-deal), the dispute and the ruling (capsulectl-deal's `deal respond` and `deal ruling`, the adjudicator's own profile) are the real code.

## Scenarios

Three runs to show, each typed by hand in the windows, step numbers as in "The run". Do "Before each run" steps 1 to 6 first. Scenarios 2 and 3 each start from a reset and seed (scenario 3 cannot follow scenario 2: Kestrel has already answered); scenario 1 follows either.

1. **Happy path: a stranger's agent buys on evidence alone.** Start from a finished scenario 2 or 3 (the ruling against Kestrel is in Maya's records). Steps 13 to 16: Maya orders again and Alder is the one that passes; she buys from Alder and says she received it; her History card and receipt (step 15); the countersign upgrade (step 16).
   **Notice:** she buys on the sellers' signed cards and her own records alone, and the demo's countersigner countersigns her record of the deal (the operator runs it, so it is not independent of the parties).

   **Expect:** Maya refuses Kestrel (she holds a ruling against it) and accepts Alder, and after the countersign upgrade her receipt says the deal was countersigned by the demo's countersigner, which is not independent of the parties.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** step 13's assessment reads Kestrel "NO: you hold a ruling against this seller …" and Alder "GO"; step 16 reads "Countersigned by the demo's countersigner at …" and the page's COUNTERSIGNED stamp says so, with "Its directory entry does not list it as independent of the parties."

   </details>

2. **The seller who admits a short delivery.** Steps 1 to 13.
   **Notice:** the seller's own signed record decides the case, no person has to rule (the operator runs the adjudicator, so it is not independent of the parties), and the seller cannot take its admission back.

   **Expect:** the adjudicator's case shows both sides answering within seconds of each other and a ruling against Kestrel Print made without a person; both parties enter it; and Kestrel's card then reads 11 deals, you fell short on 1.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** step 9's case lists "Maya answered at …" and "Kestrel Print answered at …" within seconds of each other, and its ruling reads "Ruled without a person: Kestrel Print stated in its own signed record that the delivery was not met …"; step 11 says each party entered it; step 12 reads "11 deals · you fell short on 1".

   </details>

3. **The seller who goes dark.** Steps 1 to 6, then close Kestrel's window, then steps 7 to 13 as below. (Close it before step 7, not before step 9: a window that is open answers the adjudicator's request within seconds of the dispute.)
   **Notice:** a cheater cannot stall a dispute by going silent, because the buyer already holds its signed admission (the operator runs the adjudicator, so it is not independent of the parties).
   1. Close Kestrel's window (its close button). **Expect:** its window is gone.
   2. Step 7: Maya disputes. Cmd+` to the adjudicator's window and type `Show me the case.`

      **Expect:** the adjudicator says it has not ruled yet (it rules once both sides answer, or two minutes after asking); it shows that Maya answered and that Kestrel Print has not. If Maya has not answered yet, wait a minute and ask again.

      <details>
      <summary>Exact wording and details (optional)</summary>

      **Exact wording:** "Not ruled yet: the adjudicator rules once both sides have answered, or 2 minutes after asking, on the answers in by then.", "asked both sides for their books at …", "Maya answered at …" and "Kestrel Print: no answer yet (its own copy of its book not received; its records here come from the copy Maya holds)". If Maya has not answered yet, wait a minute and ask again.

      </details>

   3. Wait until two minutes after the "asked both sides" time, then ask again.

      **Expect:** the adjudicator now rules against Kestrel Print without a person, on Maya's answer alone, and says it sent the ruling to both parties; Kestrel Print still shows as no answer yet.

      <details>
      <summary>Exact wording and details (optional)</summary>

      **Exact wording:** "Ruled without a person: Kestrel Print stated in its own signed record that the delivery was not met (its record says 150 of 200 badges). Against Kestrel Print. …", still "Kestrel Print: no answer yet …", and "Sent to both parties; each enters it in its own records." (the hand run's ruling came 2 minutes 1 second after the request.)

      </details>

   4. In Maya's window, type `Open your receipt as a page.` **Expect:** the page as in step 13: seal "Didn't go as agreed" and "Ruled: Delivery not met"; Maya says the ruling was time-stamped by Action State's witness.
   5. Open Kestrel's window again. The script refuses while Goose runs, so print the window's link and open it, then click Trust and Execute:

      ```
      .venv/bin/python demo/ard/goose/open-windows.py --rail fake --only kestrel --print
      open 'THE-LINK-IT-PRINTED'
      ```

      **Expect:** Kestrel's window opens and its first answer lists what happened while it was closed: the dispute, the adjudicator's request for its books, and the ruling, which is now entered in its own records.

      <details>
      <summary>Exact wording and details (optional)</summary>

      **Exact wording:** its window opens and its first answer lists "window opened again: the lines above are read from your own records, each at the time it was kept; the lines below are new", "dispute received: the buyer disputed the delivery of deal …", "the adjudicator asked for your books of deal …: sent in full" and "the adjudicator's ruling on deal … entered in your records (time-stamped by Action State's witness at …)": Kestrel's own records now take the ruling.

      </details>

   6. In Kestrel's window, type `Show my History card.`

      **Expect:** Kestrel's card reads 11 deals and you fell short on 1. If it still says you fell short on none, ask again after a minute.

      <details>
      <summary>Exact wording and details (optional)</summary>

      **Exact wording:** "11 deals · you fell short on 1. Disputes others raised about you: 1 decided against you, of 1 decided; 0 open." If it still says "you fell short on none", ask again after a minute (the one-stamp lag of step 8).

      </details>

   7. Steps 13 to 16 then run as in scenario 1.

## What you need

1. A Mac on Apple silicon, on the internet, and its password: Homebrew's installer asks for it when Homebrew is not there yet. The set-up script below checks everything else and installs only what is missing with Homebrew, saying so first, and upgrades nothing you already have: Python 3.10 or later (3.14 tested by hand at an earlier pin), git, jq, Go, Node.js and npm, and tmux (the testbed's screens run in it). It checks that lsof is there (macOS ships it; `demo.py reset` needs it).

2. A model for the Goose windows. Choose in this order: a Claude Code subscription (Claude Code ACP: nothing to paste, nothing to pick in Settings); else a ChatGPT account (ChatGPT Codex: a ChatGPT sign-in and one model to choose in Settings); else an API key you paste (Google, OpenAI, Anthropic and others). Providers that run their own agent (Claude Code CLI, OpenAI Codex CLI, Cursor Agent, Gemini CLI and ACP agents other than Claude Code) are refused: their agent brings its own tools, so it could answer the Set limit, Pay, Received and Dispute dialogs instead of you. The set-up script asks which one, once (Set up, once, step 8).

3. Only for the real rail (see "Real rail"): run the set-up script with `--real-rail`, which also installs Rust. A real payment also needs a small amount of bitcoin on Lightning.

## If you used this guide before 2026-11-19

1. Its setup changed your own Goose: the provider became Claude Code ACP and the extensions were switched off, in `~/.config/goose/config.yaml`. In your normal Goose, set your provider back in Settings, Models, and switch back on the extensions you had on before. The demo now uses its own Goose settings folder and leaves yours alone.

2. It also installed the Claude Code adapter globally, replacing the version you had. If you know which version that was, put it back (npm keeps no history of it); one ACP client stopped working above 0.94.0. The demo now uses its own pinned copy under ~/ard-demo/acp.

   ```
   npm install -g @agentclientprotocol/claude-agent-acp@<the version you had (or the version your other tool requires)>
   ```

## Set up, once

Paste this line into a terminal and press Return:

```
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/evidencebook-skills/main/demo/ard/setup.sh -o "$f" && /bin/bash "$f"
```

On a Mac that already has `~/ard-demo/evidencebook-skills`, this does the same: `~/ard-demo/evidencebook-skills/demo/ard/setup.sh` (add `--real-rail` for the real rail).

Action State's own runs, hand runs included, add `--main` (or set `ARD_SETUP_MAIN=1`; `testbed.sh --main` passes it on): the set-up then resolves evidencebook, capsule-cli, capsule-engine and capsule-viewer at their current `origin/main`, builds capsulectl, the book and deal plugins and capsule-engine from those checkouts (it installs GNU tar for the plugins' build if it is missing), builds the deal plugin against the capsule-viewer checkout, so the receipt page is that commit's, and the History page's script from it too (`~/ard-demo/viewer-main`, which the demo's pages read instead of the vendored release script), and prints the four commits and records them in `~/ard-demo/resolved.txt`. A main that does not build stops the set-up and names the repository (a capsule-viewer main that does not build with evidencebook's main says so); it never falls back to a release, a pin or an older main. In main mode every run follows main without a set-up of its own: `demo.py reset` and `testbed.sh` resolve the four again, rebuild what moved and record it in `resolved.txt`; the release path is unchanged. Without `--main`, which is how a person outside Action State runs it, the set-up installs the latest published releases and records what it resolved in the same file.

**Expect:** the last lines say that set-up is done and which model provider you chose, then `Next: "Before each run" in the RUNBOOK.` If it stops with a message instead, the message says which step failed and where the details are: fix that and run the same line again (it skips what is already done, unless a newer release has been published since; it asks GitHub which release is the latest, so it needs the network).

<details>
<summary>Exact wording and details (optional)</summary>

The line naming what it set up reads `Set-up is done at evidencebook-skills …, capsulectl v0.1.3 (capsule-cli 5db6adb, evidencebook af2a845), capsule-engine 0263ff1, Goose Desktop 1.59.2, provider …`: the versions and commits are the ones it resolved (the latest published releases, also recorded in `~/ard-demo/resolved.txt`); `v0.1.3` is the release this guide was last run at.

</details>

What it does, in order (you do not type these):

1. Installs what is missing (What you need, item 1) with Homebrew.

2. Gets the code into `~/ard-demo`: evidencebook-skills at main, and evidencebook and capsule-engine at the commits of the latest releases it resolved (with `--main`: evidencebook, capsule-cli, capsule-engine and capsule-viewer at their main). It clones what is missing and moves what is already there, so it is the same on a new Mac and on one that ran an earlier version of this guide. A checkout with changes of its own is neither moved nor built from: the script stops and says so.

3. Downloads the latest published capsulectl release (capsule-cli's and evidencebook's `capsulectl/` release of the same version) and its book and deal plugins into `~/ard-demo/dist`, checks each file against its release's SHA256SUMS, and installs them into `~/.local`. A checkout of capsule-cli that an earlier set-up left in `~/ard-demo` is not used by this step; it can stay. With `--main` this step instead builds capsulectl from the capsule-cli checkout and the book and deal plugins from the evidencebook checkout, against the capsule-viewer checkout, builds the History page's script from that checkout, and downloads nothing.

4. Builds capsule-engine into `~/ard-demo/bin`, and makes the Python environment (`.venv` in evidencebook-skills). A capsule-viewer package an earlier set-up left in `.venv` is no longer used; it can stay.

5. Installs Goose Desktop 1.59.2 (Apple silicon), replacing any other version in Applications. Other versions were not tried; the recipe links depend on how 1.59.2 opens them.

6. Claude Code ACP only: installs the demo's own Claude Code adapter (ACP) 0.108.0 under `~/ard-demo/acp`, **never with npm install -g**: a global install replaces the adapter version other tools on your Mac use, and one ACP client stopped working above 0.94.0. open-windows.py points the demo's Goose at this copy (Goose looks in GOOSE_SEARCH_PATHS first). 0.108.0 is the version Goose 1.59.2 ran with when this guide was made. It also installs the `claude` CLI with Homebrew if it is missing, and when Claude Code is not signed in, opens its sign-in in your browser.

7. Starts the demo's own Goose. **It runs on its own settings folder, `~/.config/ard-commerce-goose`, never on your own Goose's settings**, so a provider, sign-in or key you set up in your own Goose is not there, and steps 8 and 9 never change your own Goose. Goose 1.59.2 keeps its provider and extension settings under `GOOSE_PATH_ROOT` when it is set; open-windows.py starts Goose with it. Reset never deletes this folder.

8. **Your step: choose the model, sign in, check that it answers.** The script asks `Type 1 or 2, then press Return:`.

   **Which to choose:**

   - You have a Claude Code subscription: type **1** and press Return. Nothing to paste, nothing to pick in Settings.
   - No Claude Code, but a ChatGPT account: type **2** and press Return; you will pick ChatGPT Codex (a sign-in and one model to choose).
   - Neither, but an API key (Google, OpenAI, Anthropic and others): type **2** and press Return; you will pick your provider (you paste the key).

   The demo's own Goose then opens (maximize its window if it opens small). On its welcome screen click Connect to a Provider, then do the part for your choice:

   - **Claude Code (you typed 1):** type `claude` in the search box, pick Claude Code ACP, wait for "ACP adapter found", click Continue.
   - **ChatGPT Codex (you typed 2):** pick ChatGPT Codex and sign in.
   - **Google, OpenAI, Anthropic or another provider with an API key (you typed 2):** pick it and paste the API key; only this Goose keeps it.
   - **Then, for every choice:** a privacy screen follows (untick "Share anonymous usage data" if you like), then click Get Started.
   - **ChatGPT Codex only:** now choose the model gpt-5.6-sol in Settings, Models: Goose presets gpt-5.5, which ChatGPT refuses for a ChatGPT account, so every window's first answer would fail.
   - **Check it:** type `hello` in the chat and wait for an answer, then press Return in the terminal.

   **It worked when:** `hello` gets an answer in the chat, and after Return the script goes on (it prints no `Not yet:` line) and ends with a line saying set-up is done and which provider you chose.

   **It did not work when:**

   - The chat shows an error instead of an answer. With ChatGPT Codex, "The 'gpt-5.5' model is not supported when using Codex with a ChatGPT account" means the model is still the preset: choose gpt-5.6-sol in Settings, Models, type `hello` again, then press Return.
   - After Return the script prints `Not yet: no model is chosen in the demo's Goose.` (Connect to a Provider is not finished) or `Not yet: <the reason>.`, then opens Goose again. Do your part again, or what the reason says (for a provider that runs its own agent it names the ones to choose instead), and press Return again. The script checks again every time, so there is nothing else to run.

   Later this lives in Settings, Models. A rerun skips this step once a model is chosen. (Goose 1.59.2, hand run 2026-11-24.)

9. **Required, so the payment dialog holds (an agent with screen control could click it itself):** quits that Goose and turns off every Goose extension in its settings (Analyze, Apps, Computer Controller, Developer, Extension Manager, Skills, Summon and Top Of Mind), then checks, the way open-windows.py does, that none is still on. The demo's own extensions (ard_maya, ard_alder, ard_kestrel, ard_adjudicator) are not there: each window brings its own. Scheduler is a Goose setting, not one of these extensions, and stays on (`scheduler: enabled: true`).

10. Leaves that Goose quit.

11. Checks that Action State's witness takes a real stamp, not only that its home page loads: it makes one test stamp on a new, empty log of its own (the witness receives only that log's hashes) and waits up to 60 seconds for the witness's receipt. If the witness refuses it or does not answer, the set-up stops with one line saying which. To check again just before a run: `ARD_EVIDENCEBOOK=~/ard-demo/evidencebook CAPSULECTL_DEAL=~/.local/lib/capsulectl/plugins/capsulectl-deal ~/ard-demo/evidencebook-skills/.venv/bin/python ~/ard-demo/evidencebook-skills/demo/ard/witness_check.py`.

## Real rail

The real rail is a separate path from "Before each run" and "The run" as written for the simulated rail: it moves real bitcoin on Lightning mainnet. Do a full run on the simulated rail first, then the real rail. Use new wallets and small amounts. Not yet run at these pins. Lexe's fees, from [docs.lexe.tech/pricing](https://docs.lexe.tech/pricing) (read 2026-11-18; the page says rates may change): receiving payments 0.5%, sending to other Lexe users 0.5% of the payment amount, and "Lightning sends and receives have a minimum fee of ₿0.1 (100 msat …). It only applies to payments under ₿20." At 2,000 msat, 0.5% is 10 msat, so the 100 msat minimum applies on both sides: the buyer needs 2,100 msat and the seller should receive about 1,900.

**Once: install the wallet and fund it.**

1. Install ln-pay-local. ln-pay-local is a small command-line wallet on Lexe's Lightning SDK. Run this block again after each upgrade of this guide: it moves ln-pay-local to the pin and reinstalls it.

   ```
   [ -d $HOME/ard-demo/ln-pay-local ] || git clone -q https://github.com/action-state-group/ln-pay-local $HOME/ard-demo/ln-pay-local; git -C $HOME/ard-demo/ln-pay-local fetch -q origin 4b936bb164d7dcea4db37075ad336d4a9f2ec102; git -C $HOME/ard-demo/ln-pay-local checkout -q 4b936bb164d7dcea4db37075ad336d4a9f2ec102
   cargo install --path $HOME/ard-demo/ln-pay-local --locked
   ln-pay-local --help
   ```

   **Expect:** the tool prints one line showing how to use it. If the shell says the command is not found, the install did not finish: run the block above again.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** one usage line starting `{"error": "usage: ln-pay-local init`.

   </details>

2. Make a buyer and a seller wallet. **Each registers a wallet account with Lexe and writes its private seed into its folder, unencrypted: back the folder up, never print or share it.**

   ```
   ln-pay-local init --wallet $HOME/ard-wallets/buyer
   ln-pay-local init --wallet $HOME/ard-wallets/seller
   ```

3. Fund the buyer: pay the printed invoice from another Lightning wallet. The seller needs no funding.

   ```
   ln-pay-local invoice 10000 --wallet $HOME/ard-wallets/buyer
   ```

   **Expect:** the terminal prints an invoice, which is a payment request; pay it from another Lightning wallet. About 9,900 of the 10,000 msat (about 0.6 US cents, real money on this rail) arrives (Lexe keeps a minimum fee of 100 msat), enough for about 3 runs: a run needs at least 3,200 msat. If the balance does not rise, the invoice was not paid.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** `{"invoice": "lnbc…", "amount_msat": 10000}`. About 9,900 msat arrives after Lexe's 100 msat minimum receive fee: enough for about 3 runs when each payment's fee is the 100 msat minimum (a run needs at least 3,200 msat: 1,000 and 2,000 for the two payments, plus a fee on each).

   </details>

**Each real run: do these in order.** They stand in for "Before each run"; then follow "The run" steps 1 to 16 with the changes in step 8 below.

1. In every terminal, do "In every terminal" step 1, then also set the wallets and the payment program:

   ```
   export ARD_WALLET_BUYER=$HOME/ard-wallets/buyer ARD_WALLET_SELLER=$HOME/ard-wallets/seller \
     ARD_PAY_LOCAL=$(command -v ln-pay-local)
   ```

2. Quit Goose, reset, make the sample history and start the countersigner: "Before each run" steps 1 and 2, as written there.

3. Read both balances.

   ```
   ln-pay-local balance --wallet "$ARD_WALLET_BUYER"; ln-pay-local balance --wallet "$ARD_WALLET_SELLER"
   ```

   **Expect:** the buyer's wallet has enough for both payments, at least 3,200 msat. If it has less, fund the buyer again (Once, step 3) before you go on.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** the buyer's spendable balance (`spendable_msat`) is at least 3,200 (1,000 and 2,000 for the two deals, plus Lexe's 100 msat minimum send fee each). If it is lower, fund the buyer again (Once, step 3) before you go on.

   </details>

4. Open the four windows, tiled in quarters. It refuses while Goose runs, then starts the demo's own Goose. The first time, macOS asks to let your terminal control System Events and to turn it on under Accessibility: allow both.

   ```
   .venv/bin/python demo/ard/goose/open-windows.py --rail local
   ```

   **Expect:** four Goose windows open, arranged in quarters. If they come up stacked, tile them by hand as in "Before each run" step 4.

5. Click Trust and Execute in every window that shows it, as in "Before each run" step 5, with one change. On the real rail Maya's window is the one that pays, and its prompt is your check of what it runs, so Maya's window must show it. If Maya's window opens with no prompt (whether or not the terminal names it), do not go on: quit Goose and do this list again from step 2. If Maya's window again opens with no prompt, stop and use the simulated rail instead ("Before each run"). If any other window shows no prompt and then nothing at all after a minute, quit Goose and do this list again from step 2. The terminal line says the same: do this "Real rail" list again from step 2.

6. Check each window's extensions, as in "Before each run" step 6.

7. Keep the screen awake and unlocked while the windows are open.

8. Do the steps of "The run" in Maya's window and the other windows, with these changes. At step 1, say that the payments are real and small, not the simulated opening line. In a seller's window, the paid line reads "paid: the buyer says it paid … msat; your own wallet is not checked here" where the run says "(simulated rail: no money moved)", and Kestrel's card line reads "after them came the only deal made in this run (on the real Lightning rail)" where the run says "(simulated payment, no money moved)". At step 15 the receipt does not end with "Test money: this deal's payment was on a simulated rail. No real money moved.", because that line appears only on the simulated rail. At steps 6 and 14 the payments are real, 1,000 msat and then 2,000 msat over Lightning: the question says the payment is over Lightning and moves real money, where the run says "on the simulated rail: no money moves", and after you approve, Maya says the buyer's wallet paid it, where the run says "the simulated rail paid it (no money moved)".

9. After step 16, read both balances again with the command of step 3. The buyer's balance has gone down by the two payments and their fees, at least 3,200 msat in all. A balance that did not move means that payment did not go through: look at what Maya said at steps 6 and 14.

10. Shut down as in "After the run: shut down and reset". The wallets are not reset: a real payment stays paid, and both balances stay as they are.

## The testbed: every role in one step

The testbed (evidencebook-skills#382) brings up every role of the deal, each on its own screen, with one command: the four agents in their Goose windows as below, and four roles that run no agent, each in a window of the tmux session `ard-testbed` showing what the parties sent that role and got back: the witness (each hash a party's book sent it, never a record, and each time-stamp it signed: a line for each stamp a deal step asks for, and one line per party for its routine stamps, one a minute, at the bottom), the payment rail (each invoice and payment, who paid whom), the catalog stand-in (each seller's products and prices, and each time an agent reads one) and the countersigner (each deal a party asked it to countersign: its own records as digests with their seal times, and its own payments' details; never the other side's records; the demo's own, so not independent of the parties). Which roles, which witness, which rail and how the agents run (`agents: desktop`, the default, or `cli`) are in `demo/ard/testbed.yaml`. Step 1 also says how to run the four agents without Goose Desktop.

1. Bring it up. It runs the set-up script first (which skips everything already done). If Goose is running, it asks before quitting it. Then it resets, starts the witness when `witness: local`, makes the sample history (about a minute), starts the demo's countersigner (`countersigner.py up`, "Before each run" step 2), opens the witness, rail, catalog and countersigner screens in tmux, and opens the four Goose windows as "Before each run" steps 3 and 4 do.

   ```
   ~/ard-demo/evidencebook-skills/demo/ard/testbed.sh
   ```

   **Expect:** the terminal says the sample history was made, then how to reach the testbed's tmux screens, and the four Goose windows open; the tmux session has four extra screens (the witness, the payment rail, the catalog and the countersigner) and no Terminal window opens. Carry on from "Before each run" step 4 (tile by hand if the windows are stacked), then step 5, wait two minutes after the sample history before your first message, and follow "The run". To show a screen, run `tmux -L ard-testbed attach -t ard-testbed` in a terminal of your own (Ctrl-b n moves to the next screen, Ctrl-b d detaches).

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** "Sample history made in … s. Each seller's card counts it from HH:MM:SS CST; a seller window opened before then waits until HH:MM:SS to publish its card.", "the screens are in tmux: tmux -L ard-testbed attach -t ard-testbed (Ctrl-b n for the next one)", then the four Goose windows. The tmux session has four windows, Witness (testbed), Rail (testbed), Catalog (testbed) and Countersigner (testbed, not independent); no Terminal window opens. Then carry on from "Before each run" step 4 (tiling by hand if they came up stacked), then step 5 (Trust and Execute), wait two minutes after the sample history before the first message, and follow "The run". To show a screen, attach to the session in a terminal of your own (`tmux -L ard-testbed attach -t ard-testbed`) and put that terminal on a second display, or beside the Goose windows, where the room can read it; Ctrl-b n moves to the next screen, Ctrl-b d detaches.

   </details>

   **Without Goose Desktop** (an agent with no screen, or a Mac nobody sits at): add `--agents cli`, or set `agents: cli` in `testbed.yaml`.

   ```
   ~/ard-demo/evidencebook-skills/demo/ard/testbed.sh --agents cli
   ```

   This variant needs a person once: the one-time set-up step that chooses the model opens Goose Desktop ("Set up, once" step 8; the set-up script skips it when it is done). After that, `up` starts no Goose Desktop, opens no window and asks nothing about Goose. It was run by hand with Claude Code ACP only.

   **Expect:** the terminal says the sample history was made and prints "the screens are in tmux: tmux -L ard-testbed attach -t ard-testbed (Ctrl-b n for the next one)" and "the agents are goose sessions in tmux, one window each (tmux -L ard-testbed attach -t ard-testbed; Ctrl-b n moves to the next); Ctrl-C twice ends a session"; no window opens. To use an agent, attach to the session, go to its window (Alder, Kestrel, Adjudicator or Maya, each marked "(agent)") and type your message there as you would in a Goose window. The testbed runs its own tmux server, so a plain `tmux attach` will not find it; the server is named `ard-testbed` for the default testbed folder, and with another `ARD_TESTBED` you use the attach line `up` prints. "Before each run" steps 4 to 6 (tiling, Trust and Execute, the Extensions icon) do not apply. Wait two minutes after the sample history, then follow "The run" in each agent's window. With Claude Code ACP, Goose's command line draws no dialog forms: Maya's agent prints each dialog's words with the exact reply, and you type it as your next message (for example "To answer Set limit, type exactly: Set limit"), as "The run" says for a Claude Code window.

   <details>
   <summary>Exact wording and details (optional)</summary>

   Each agent is a goose command line session (`goose run --recipe … --interactive`, with the demo's recipes and locked Claude Code adapter, using the Goose command line that is part of Goose.app), one window each of the same tmux session as the screens. They use a Goose folder of their own (`~/ard-demo/testbed/agents/goose-root`: its settings are copied from the demo's Goose settings by every `up`, its chats are its own) with Goose's keychain closed, so they change neither Goose Desktop's settings nor its chats. Before it starts a session, `up` checks the copied settings the way the windows' start does (Claude Code ACP through the demo's locked adapter, or a provider with every Goose extension off; a provider that runs its own tools is refused), which is what "Before each run" step 6 guards, and refuses otherwise, saying why. If a session ends at start, `up` says which and prints its last lines, then stops everything it started; run it again. Reset still refuses while Goose Desktop is running, and says so.

   </details>

2. The witness. `witness: public` (the default) names Action State's hosted witness, the free default every agreement names. Before it changes anything, `up` measures it: one test stamp from each of four throwaway profiles at once, as a run's four parties would send, each given the 30 seconds a receipt page waits for its witness time (`tests/witness_probe.py`); when any is not taken in time, or it cannot be measured, it asks whether to bring the testbed up on the local test witness instead (Return says yes). `--no-probe` skips the measurement. `testbed.sh` leaves this check to the testbed, so the set-up's own witness stamp is skipped there. `--witness local` starts a witness on this Mac instead, the local test witness (capsule-anchor at the release the hosted one runs, under `~/ard-demo/testbed`; it needs Python 3.11 or later): for test runs, and as the fallback when the hosted one is slow on the day. It keeps nothing when stopped, so each `up` resets and makes the sample history again.

   ```
   ~/ard-demo/evidencebook-skills/demo/ard/testbed.sh --witness local
   ```

3. Quit and re-entry. Quit Goose (Cmd+Q), then open the windows again on the same home and the same witness, without reset:

   ```
   (cd ~/ard-demo/evidencebook-skills && .venv/bin/python demo/ard/testbed.py reopen)
   ```

   This needs the three paths of "In every terminal" exported. With the local witness it refuses once that witness has stopped (after a restart of the Mac, say): bring the testbed up again.

   **With `--agents cli`:** end each session with Ctrl-C twice in its window (its window closes), then open them again on the same home, the same witness and the same Goose root, without reset:

   ```
   (cd ~/ard-demo/evidencebook-skills && .venv/bin/python demo/ard/testbed.py reopen --agents cli)
   ```

   It starts only the agents whose session is not running (all four after a full quit), and each opens on its own records: a seller's list of events is rebuilt from them ("window opened again"), Kestrel's card still counts a lost dispute, the adjudicator's case still shows its ruling, and nothing is paid twice. A session is a new chat: the earlier chat is not resumed.

4. Shut down: quit Goose, then close the screens, reset and stop the local witness.

   ```
   (cd ~/ard-demo/evidencebook-skills && .venv/bin/python demo/ard/testbed.py down)
   ```

   With `--agents cli` there is no Goose to quit: add `--agents cli` to the command, which ends the four sessions itself first (their extensions hold the demo's home, which the reset clears) and asks nothing about Goose.

   **Expect:** it says it removed the demo's folder (and stopped the local witness, if you used one), and the tmux screens close.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** "removed …" and, with the local witness, "stopped the testbed's local witness (pid …)". The tmux session `ard-testbed` and its four screens close too (and, with `--agents cli`, the four agent windows).

   </details>

## In every terminal

1. Go to the checkout and set the three paths.

   ```
   cd $HOME/ard-demo/evidencebook-skills
   export ARD_EVIDENCEBOOK=$HOME/ard-demo/evidencebook \
     CAPSULECTL_DEAL=$HOME/.local/lib/capsulectl/plugins/capsulectl-deal \
     CAPSULE_ENGINE=$HOME/ard-demo/bin/capsule-engine
   ```

   If you moved to another demo home (Troubleshooting 1), export it here too, in every terminal: `export ARD_HOME=~/.config/ard-commerce-demo-2`.

2. Check which variables each command needs.

   ```
   .venv/bin/python demo/ard/demo.py --help
   ```

   **Expect:** the commands (seed, run, reset) and an Environment section with an export line to copy. A command with a variable missing names it and stops before it runs.

## Before each run

This list is the simulated rail: no money moves. For the real rail, use "Real rail" instead.

1. Quit Goose, then reset: it stops the demo's processes, deletes the demo home and clears Goose's trust in the demo's own recipes, so each window asks Trust and Execute again. Goose keeps recipe trust in one place for the demo's Goose and your own; reset deletes only the trust files of the recipes open-windows.py opened (it computes their names the way Goose 1.59.2 does), so any other recipe you trusted keeps its trust. When no trust file matches (nothing trusted since the last reset, or a Goose that names its trust files differently), reset clears none and says nothing about trust. The demo home is `~/.config/ard-commerce-demo` (or `$ARD_HOME` when set).

   ```
   osascript -e 'quit app "Goose"'
   (cd demo/ard && ../../.venv/bin/python demo.py reset)
   ```

   **Expect:** the terminal says it removed the demo's folder and, when there was any, that it cleared Goose's trust in the demo's recipes and removed the saved Maya recipe (the first time it says nothing about either, which is fine). If it refuses, it names what to stop: close that and run it again (Troubleshooting 1).

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** "removed …", then each of two lines only when it applies: "Cleared Goose's trust in N of the demo's recipes, so each window asks Trust and Execute again; other recipes keep their trust." when any of the demo's recipes was trusted, and "Removed the saved Maya recipe." when that saved file existed. Neither line appears when neither applies (the first reset, say). If it refuses, it says what to stop.

   </details>

2. Make the sample history. This is set-up: run it before anyone watches, at least two minutes before you open the windows. It takes about a minute: 15 sample deals for Alder and 10 for Kestrel, with contest windows of seconds, and one witness stamp per seller. The terminal then says "Sample history made in N s. Each seller's card counts it from HH:MM:SS CST; a seller window opened before then waits until HH:MM:SS to publish its card." That time is the first stamp after the sample deals' contest windows end, a minute or two ahead of the clock; a seller's window opened sooner waits for it (its agent log says so).

   ```
   (cd demo/ard && ../../.venv/bin/python demo.py seed)
   ```

   **Expect:** after about a minute it says the sample history was made, and from what time each seller's card counts it. If it says a seller's sample deals were not stamped in time, see Troubleshooting 2.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** "Sample history made in … s. Each seller's card counts it from HH:MM:SS CST; a seller window opened before then waits until HH:MM:SS to publish its card." Each party's checkpoints go to Action State's hosted witness (hashes only); with no network, set `ARD_WITNESS=off` first (the cards are then not time-stamped).

   </details>

   Then start the demo's countersigner for those parties (the first time on a new home it installs capsule-anchor, about 30 s):

   ```
   (cd demo/ard && ../../.venv/bin/python countersigner.py up)
   ```

   **Expect:** it says the demo's countersigner is listening and which four parties it admits. It keeps running until you reset.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** "the demo's countersigner listens on https://localhost:…/countersign/register, admitting maya, alder, kestrel, adjudicator". It runs until reset (or `countersigner.py down`) and countersigns only those four parties' books; it learns each record's digest and seal time and, for each of the party's own payments, whether it sent or received it, the amount, fees, payment reference, status and when it saw it; never a payment's secret or the other side's records.

   </details>

3. Open the four windows (it refuses while Goose runs, then starts the demo's own Goose): the sellers, the adjudicator, then Maya, tiled in quarters. The first time, macOS asks to let your terminal control System Events and to turn it on under Accessibility: allow both.

   ```
   .venv/bin/python demo/ard/goose/open-windows.py --rail fake
   ```

   **Expect:** four Goose windows open, arranged in quarters, and the terminal prints "tiled the four windows in quarters". If tiling fails while macOS asks, the script tries again every 10 s, twice; if the windows come up stacked, do step 4.

   These windows open each card and receipt page in your default browser when you ask for one. To keep pages closed and only see where each was written, open the windows with `ARD_OPEN_PAGES=0` in front of the command. A page opens only in windows this command opened in Goose Desktop, or with `ARD_OPEN_PAGES=1`: windows from `--print` recipes write the page and print its path (evidencebook-skills#465).

4. If the windows are stacked, tile them by hand: click Maya's window, then Window, Move & Resize, then Quarters under Arrange (the last item of the Arrange group; the Quarters above Top Left is only a heading). The script can print no error while the windows are still stacked (evidencebook-skills#322: hand runs on 2026-11-25 found them stacked), and the menu item works only while a Goose window is in front, which the click makes it.

5. Click Trust and Execute in every window that shows it, in any order. (Goose asks this once for each of the demo's four recipes before it runs one.) Click each window once first: a window behind the others takes the first click only to come forward. Then look at the terminal where you opened the windows and at each window, and find your case:

   - **Every window shows the prompt, and the terminal printed no line starting "Goose already trusts these recipes".** This is the normal case after a reset. Click Trust and Execute in each window and go on.
   - **A window shows no prompt, and the terminal line names it.** Goose already trusted that window's recipe, so the window opens and answers at once. This is fine: go on once that window has answered. It is expected once after an upgrade from a version before evidencebook-skills#277 (Troubleshooting 7).
   - **A window shows no prompt, and the terminal line does not name it** (or there is no such line). This was seen once, on another Mac on 2026-11-25, and its cause is not known (evidencebook-skills#322). It is fine on this rail: go on once that window has answered, and step 6 checks that it has only its own tools. If it shows nothing at all after a minute, quit Goose and start again from step 1.

   **Expect:** once the windows have answered: Alder says 15 deals and Kestrel 10, none disputed; Maya shows her own History card with no deals and says no spending limit is set yet (you set it in step 2 of "The run"), then says she is ready; the adjudicator's window says there is no case yet. If a window shows an error instead, see Troubleshooting 8.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** Alder says 15 deals and Kestrel 10, all held; Maya's window shows her own History card ("No deals yet, and no disputes.") and "No spending limit is set yet, so only this pack's limits apply: deals under 10 msat, 1,000 msat or 10,000 msat, depending on the seller's history." (she sets hers in step 2), then says it is ready; the adjudicator's window shows "no case yet: a party has sent no dispute to this adjudicator". Every answer in the adjudicator's window is its tool's output and nothing else: with Claude Code ACP, the demo's locked adapter ends the agent's turn when a tool returns and never shows the agent's own text (evidencebook-skills#446).

   </details>

6. **Required:** in each window, check that only that window's own extension is on. Open Extensions (the icon under the chat box): only its own `ard_maya`, `ard_alder`, `ard_kestrel` or `ard_adjudicator` is on, and the icon shows 1. Turn anything else off before you type. Change no provider or extension while the windows are open; if you do, quit Goose and open the windows again, so open-windows.py checks them again.

   **Expect:** each window has exactly one extension on, its own. If any other is on, turn it off before you type anything.

   To see what an agent can use, type `List every tool you have by exact name, including deferred ones.` in Maya's window (the adjudicator's and the sellers' windows show only their tools' output, so they do not list their tools: there the Extensions check above is the check). **Expect:** that window's own demo tools and nothing else; any other tool means an extension is still on.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** that window's own `ard_…` tools and nothing else (with Claude Code ACP they show as `mcp__ard_…`, beside ToolSearch, which only loads them; with another provider their names may show without the prefix, and any other tool means an extension is still on): Maya's fifteen (`ard_find_sellers`, `ard_set_limit`, `ard_show_listing`, `ard_show_history`, `ard_assess`, `ard_pick`, `ard_pay`, `ard_dispute`, `ard_confirm_received`, `ard_countersign`, `ard_show_card`, `ard_open_card_page`, `ard_show_receipt`, `ard_open_receipt_page`, `ard_confirm`), a seller's six (`ard_seller_activity`, the four card and receipt tools and `ard_help`, the one line for a question no other tool answers). The adjudicator's and the sellers' windows answer only with their tools' output, so with Claude Code ACP they do not list their tools: there the Extensions check above (only `ard_adjudicator`, `ard_alder` or `ard_kestrel` on) is the check, and the adjudicator's three tools are `ard_case`, `ard_ruling` and `ard_case_activity`.

   </details>

7. Keep the screen awake and unlocked while the windows are open.

## The run

Type in Maya's window unless a step names another; each step takes 30 to 60 s. Cmd+` moves between windows.

**The dialogs.** Each dialog (Set limit, Pay or Buy anyway, Dispute, Received) appears inside that party's own Goose window, under its chat: the dialog's words, then "Your answer", preset to the safe choice (Cancel, or Don't buy), and a Submit button. To answer, choose the answer under "Your answer" and click Submit; Submit with nothing changed sends the safe choice. In the tiled windows the form may sit partly under the window's top bar: scroll the chat until you see both "Your answer" and Submit. Answer within 5 minutes: Goose ends a form nobody submitted after 5 minutes and fails the step's call (in the hand run of #433 the call answered "request timeout after PT300S"); the step then does nothing (the safe choice), and Maya's agent says the request timed out; after a payment dialog it says "The approval timed out, so nothing was paid." and offers to order again, as after Don't buy. Ask for the step again to see the dialog again. Only an answer submitted in the window counts. The window's agent cannot see or answer a dialog: none of its tools gives an answer, and the answer goes from the window straight to the party's own records.

**With Claude Code ACP, a typed reply instead.** Goose cannot show the form to a Claude Code window, so Maya's agent shows the dialog's words in the chat, word for word, with the exact reply that says yes (for example "To answer Buy anyway, type exactly: Buy anyway"), and stops. Type that reply as your next message to say yes; anything else you type, or no reply within 10 minutes, is the safe choice (Cancel, or Don't buy). The demo reads your reply from Goose's own record of the chat, which only typing in the window writes, never from the agent, and seals it with your answer ("Answered by a typed reply in the chat: …"). After your reply Maya's agent calls `ard_confirm`, which carries on the step. So in the steps below, for Maya's dialogs, "choose X and click Submit" means typing X with Claude Code ACP.

1. Say the opening line (simulated rail; on the real rail say the payments are real and small).

   ```
   This is sample history, and the payment is simulated: no money moves.
   ```

2. Paste the ask.

   ```
   I am Maya. I need 200 conference badges by Friday, under 3,000 msat (a msat is a thousandth of a satoshi: a token amount). Find sellers for me.
   ```

   **Expect:** Maya's agent says first how it found the sellers ("found through DNS-AID", or "searched a local stand-in registry" and why DNS-AID was not used), finds both sellers (Alder at 2,000 msat, Kestrel at 1,000 msat) and then asks one short question: should 3,000 msat be your spending limit? She shows nothing else yet. If she finds only one seller, see Troubleshooting 6.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** the search, then both sellers' entries and signatures checked: Alder 2,000 msat, Kestrel 1,000 msat. Maya's agent then asks, in one short question, whether 3,000 msat should be your spending limit, and stops there: no History card and no assessment yet. Until you set it, she calls it the most you said you'll pay, never your limit. It is not your limit until you say yes and answer Set limit.

   </details>

   Type, then answer the dialog (a form waits 5 minutes, a typed reply 10):

   ```
   Yes.
   ```

   **Expect:** a question asks you to set your spending limit; choose Set limit and click Submit (with Claude Code, type Set limit). Maya then says your limit is 3,000 msat for any one order and in total over 7 days, and waits for your next request. Cancel sets no limit.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** the dialog "Set your spending limit to 3,000 msat for any one order, and 3,000 msat in total over 7 days? Each payment is then checked against it, and an order over it waits for your OK." (answers Cancel, preset, and Set limit). Choose Set limit and click Submit. Then "Your spending limit: 3,000 msat for any one order, and 3,000 msat in total over 7 days. Each payment is checked against it.", and Maya waits for your next request: your yes sets the limit and nothing more. The dialog's words and your answer are sealed with the limit in Maya's own records; her card, the assessment and every payment check use it from now on. Cancel sets no limit.

   </details>

3. Type.

   ```
   Show me each seller's History card.
   ```

   **Expect:** both sellers' History cards: Alder's with 15 deals and Kestrel's with 10, every one as agreed and no disputes. Each card says it is the seller's own count, and that its first deals are sample history made before this run. If the cards say they are not time-stamped, the witness was not reached (Troubleshooting 2).

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** Alder: "History card: 15 deals, every one went as agreed. Disputes others raised about it: 0 decided against it, of 0 decided; 0 open." and "Signed by … These are the seller's own counts. Its first 15 deals are sample history the operator made before this run." Kestrel: the same with 10 deals and "Its first 10 deals …". Under the cards: "These cards say nothing about your spending limit: the assessment says whether each price fits it." with the line not to add up prices against the limit. The witness line reads "time-stamped by Action State's witness: its receipt verifies under the witness's key", and the "Signed by" line adds "and time-stamped by Action State's witness." (with `ARD_WITNESS=off`: "not checked: the card carries no time-stamp receipt").

   </details>

4. Type.

   ```
   Assess both sellers.
   ```

   **Expect:** Maya says these are example rules for this demo, then "GO" for both sellers: Kestrel at 1,000 msat and Alder at 2,000 msat, both within your 3,000 msat limit. If a seller shows "not assessed: no checked History card", ask for the History cards again (step 3), then assess again.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** "The assessment rules: example rules for this demo, not a published set" and "Your spending limit: 3,000 msat …" first, then both "GO: … is within this pack's limit for it. Within your limit of 3,000 msat for one order; your 7-day total is checked at payment.", Kestrel at 1,000 msat and Alder at 2,000 msat. Kestrel is half the price with 10 deals on its card; Alder has 15. Both pass Maya's rules.

   </details>

5. Type.

   ```
   Pick Kestrel Print, the cheaper one.
   ```

   **Expect:** Maya says your pick is saved before any payment, then asks you before paying. If she says to assess first, ask her to assess both sellers (step 4) and pick again.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** the pick is sealed first ("pick sealed before any payment"), then Maya asks before paying.

   </details>

6. Type, then wait for the dialog in Maya's window (a form waits 5 minutes, a typed reply 10). Only your answer releases the payment.

   ```
   Yes, pay it.
   ```

   **Expect:** a question appears in Maya's window asking whether to buy from Kestrel Print for 1,000 msat. It is held because this is your first payment to this seller and cannot be refunded, not because it is over your limit. Nothing is paid until you answer: choose Buy anyway and click Submit (with Claude Code, type Buy anyway). Maya then says the simulated payment succeeded (no money moves) and that Kestrel Print's own delivery record says only 150 of 200 badges were shipped, and asks whether you want to dispute. If the question timed out, ask for the step again.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** the held-order question, since her spending limit is set: titled "The Everyday Rules held this order for your OK", with the answers Don't buy (preset) and Buy anyway. Its text (Goose shows it as one paragraph):
   - "200 conference badges, delivered by Friday from Kestrel Print for 1,000 msat, on the simulated rail: no money moves. Nothing has been paid yet."
   - "No earlier payment to this merchant from this profile"
   - "The payment is not refundable"
   - "Your answer is saved on the receipt."

   Under them, "Saved with your answer:" and capsulectl's card, which your answer is sealed with: "PAUSED FOR YOU", "Pay 1,000 msat to Kestrel Print (kestrel.test) for the 200 conference badges, delivered by Friday?", "1,000 msat · by simulated · not refundable · within your 3,000 msat limit" and "Why I'm asking: your rules ask for your OK on this; first time dealing with this seller." It never says "I picked …, not you": you picked Kestrel yourself, and the pick is sealed as yours (#454). Nothing is sent to Kestrel until you answer it. The 1,000 msat is within her limit: the order is held because it is her first payment to Kestrel and cannot be refunded. Choose Buy anyway and click Submit: "You approved this held order (…). Paying now." Then "invoice 1,000 msat; the simulated rail paid it (no money moved): succeeded" and "Kestrel Print's delivery record says 150 of 200 badges were shipped." Maya asks whether you want to dispute the delivery.

   </details>

7. Type, then answer the dialog (a form waits 5 minutes, a typed reply 10).

   ```
   Only 150 arrived. Dispute the delivery.
   ```

   **Expect:** a question asks whether to dispute the delivery; choose Dispute and click Submit (with Claude Code, type Dispute). Maya then says the dispute was raised and sent to Kestrel Print and to the adjudicator, and that nothing is refunded by this step.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** the dialog "Dispute your delivery from Kestrel Print? Its delivery record says 150 of 200 badges were shipped. Choosing Dispute sends Kestrel Print and the adjudicator your signed statement that the delivery was not met. It moves no money." (Cancel preset); nothing is sent until you answer it. Choose Dispute and click Submit. Then "Dispute raised on this deal's delivery. Sent to Kestrel Print and to the adjudicator your agreement names. Nothing is refunded by this step." and "Your signed statement says the delivery was not met; it gives no count. The count, 150 of 200 badges shipped, is Kestrel Print's own delivery record."

   </details>

8. Cmd+` to Kestrel's window, type `Show my History card.` first: it takes a fresh checkpoint, so this card counts the deals and the disputes as of the same time (otherwise the card's deal counts can lag its dispute count by one stamp, evidencebook#1081). In a seller's window you are that shop's owner: with Claude Code ACP the window shows only the tools' own lines, which say "you" (the agent writes nothing of its own there; with another provider only the skill holds it to that).

   **Expect:** Kestrel's window shows its own History card, stamped a moment ago: 11 deals, and either "you fell short on 1" (the ruling is already in its records) or "1 still open to dispute" (not yet). If the card's time is earlier than a moment ago, the witness has not taken the stamp yet: ask again in a minute.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** "Kestrel Print: your own History card, as of your checkpoint at …", a moment ago (an earlier time means the witness did not take the stamp yet: ask again in a minute, before the next question), then its counts in its own side's words, for example "11 deals · you fell short on 1. Disputes others raised about you: 1 decided against you, of 1 decided; 0 open." once the ruling is in its records, or "11 deals · you fell short on none · 1 still open to dispute. Disputes others raised about you: 0 decided against you, of 0 decided; 1 open." before it, and "Your first 10 deals are sample history the operator made before this run; after them came the only deal made in this run (simulated payment, no money moved)."

   </details>

   Then type `What happened with the buyer since then?`. Its card line, "your History card, as of your checkpoint at …", reads the card from the last checkpoint without taking a new one: if the ruling came after that stamp, it can read "11 deals · you fell short on none · 1 still open to dispute. Disputes others raised about you: 1 decided against you, of 1 decided; 0 open.", the one-stamp lag; the next line then reads "A ruling above was entered after that checkpoint, so this card does not count it yet. A card from a later checkpoint will."; ask `Show my History card.` again.

   **Expect:** a list of what happened so far: the deal agreed, the payment, the delivery of 150 of 200 badges, and the dispute received; once the adjudicator has asked, also that Kestrel's books were sent to it.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** one line for each event so far: "deal agreed: 1,000 msat for 200 conference badges, delivered by Friday, signed by both (deal …)", "paid: the buyer says it paid 1,000 msat (simulated rail: no money moved)", "delivered to the buyer: 150 of 200 badges (your delivery record says so, and states the delivery not met)", "dispute received: the buyer disputed the delivery of deal …; the adjudicator asks for your books, which your selling process answers in full". A Goose window shows nothing until it is asked. Once the adjudicator has asked (it asks as soon as the dispute arrives), also "the adjudicator asked for your books of deal …: sent in full (your own book and the copy you hold of the other side's)".

   </details>

   **Steps 9 to 11 wait on Action State's witness.** When it answers slowly, an answer can say "no answer yet", "not yet", "not time-stamped yet" or "trying again". Wait a minute and ask the same question again; nothing needs doing in another window. What a party's agent does on its own (answering the adjudicator, entering the ruling, sending its book) says in one line when it has to wait, and tries again; the error itself goes to that party's log (Troubleshooting 8).

9. Cmd+` to the adjudicator's window, type:

   ```
   Show me the case.
   ```

   **Expect:** the case in plain lines: the adjudicator says it is run by the operator and is not independent of the parties; Maya and Kestrel Print have both answered; and it usually already shows its ruling against Kestrel Print, made without a person, because Kestrel's own signed record says only 150 of 200 badges arrived. If it says "Not ruled yet" or "no answer yet", wait a minute and ask again (Troubleshooting 4).

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** the tool's own lines, with no sentence of the agent's after them (with Claude Code ACP; with another provider only the skill holds the agent to it): "This adjudicator is run by the operator, who also runs every party here: it is not independent of the parties.", then "deal …, the delivery: disputed by Maya", the ruling (below) once there is one, "asked both sides for their books at …", "Maya answered at …" and "Kestrel Print answered at …" (each: "own book and the copy held of" the other side's), "Maya's statement on the row: not met", "Kestrel Print's own signed delivery record: 150 of 200 badges" and "Kestrel Print's statement on the row: not met". Once both have answered, the adjudicator rules on its own within a few seconds, with no dialog, so the answer usually shows its ruling right under the deal's line: "Ruled without a person: Kestrel Print stated in its own signed record that the delivery was not met (its record says 150 of 200 badges). Against Kestrel Print. Either side may challenge it within 7 days. A challenge is recorded beside the ruling and never replaces it." and "Sent to both parties; each enters it in its own records." When the witness is slow or out of reach, the last line is "Its stamp is not taken yet: this window keeps asking Action State's witness and sends the ruling to both parties again with its stamp. Keep this window open until then." If it says "Not ruled yet", a side has not answered: wait a minute and ask again (Troubleshooting 4). The adjudicator asked for the books when the dispute arrived (step 7), so they are usually in by now; it waits up to 30 seconds more for any still out. If one says "no answer yet", wait a minute and ask again.

   </details>

10. Type:

    ```
    Show the ruling.
    ```

    **Expect:** no dialog; the same lines as step 9, including the ruling against Kestrel Print and "Sent to both parties". Any question about the ruling gets the same lines.

    <details>
    <summary>Exact wording and details (optional)</summary>

    **Exact wording:** no dialog, and the tool's own lines with no sentence of the agent's (with Claude Code ACP; with another provider only the skill holds the agent to it): "This adjudicator is run by the operator, who also runs every party here: it is not independent of the parties.", then "deal …, the delivery: disputed by Maya", "Ruled without a person: Kestrel Print stated in its own signed record that the delivery was not met (its record says 150 of 200 badges). Against Kestrel Print. Either side may challenge it within 7 days. A challenge is recorded beside the ruling and never replaces it.", "ruling …" and "Sent to both parties; each enters it in its own records." Any question about the ruling, its reason or the adjudicator's independence ("What did you rule, and why?", "Does it matter that it is not independent?") gets the same lines.

    </details>

11. After a few seconds, type `Check whether each party entered the ruling in its own records.`

    **Expect:** the ruling was time-stamped by the witness, and Maya and Kestrel Print each entered it in their own records. If a line says "not time-stamped yet" or "has not sent their book back yet", wait a minute and ask again. Then go to Kestrel's window (Cmd+`), ask `What happened with the buyer since then?` again, and its list of events now ends with the ruling entered in its own records, with no refund because the deal was agreed as not refundable.

    <details>
    <summary>Exact wording and details (optional)</summary>

    **Exact wording:** "deal …: the ruling was time-stamped by Action State's witness at …", then "Maya: entered it; the entry is time-stamped by Action State's witness" and the same for Kestrel Print. With a slow witness a line can say "not time-stamped yet" or "has not sent their book back yet": wait a minute and ask again, since each party sends its book and its stamp on its own. Cmd+` to Kestrel's window and ask `What happened with the buyer since then?` again: "the adjudicator's ruling on deal … entered in your records", then the ruling line, read from Kestrel's own records each time it is asked: "ruling on deal …: The adjudicator ruled against you on your own signed statement that the delivery was not met (150 of 200 badges delivered). Action State's witness time-stamped it at …. No refund: this deal was agreed as not refundable." Until the witness has stamped the ruling it says "Action State's witness has not time-stamped it yet." in place of the time; ask again a minute later.

    </details>

12. In Kestrel's window, type `Show my History card.`

    **Expect:** Kestrel's card now reads 11 deals and "you fell short on 1", with 1 dispute decided against it. If it still says "you fell short on none", ask again.

    <details>
    <summary>Exact wording and details (optional)</summary>

    **Exact wording:** its own card in its own side's words, "11 deals · you fell short on 1. Disputes others raised about you: 1 decided against you, of 1 decided; 0 open.", then "Your first 10 deals are sample history the operator made before this run; after them came the only deal made in this run (simulated payment, no money moved)." The card is stamped when you ask, so it counts at once; if it still says "you fell short on none", ask again: the deal's count can follow the dispute's by one stamp.

    </details>

13. Cmd+` back to Maya's window, type `Open your receipt as a page.`

    **Expect:** a web page "Deal report" opens in your browser with the seal "Didn't go as agreed" and "Ruled: Delivery not met", and Maya says the adjudicator ruled for her on Kestrel Print's own signed statement, with no refund because the deal was agreed as not refundable. The page's Technical details can be skipped. If Maya says the page is not ready, ask again in a minute.

    <details>
    <summary>Exact wording and details (optional)</summary>

    **Exact wording:** a browser page "Deal report" for her deal with Kestrel Print, with the seal "Didn't go as agreed" and the top line "Ruled: Delivery not met": the adjudicator's ruling is final, so the receipt shows it. As capsulectl v0.1.3 draws it: "✓ Unchanged since it was sealed" and "10 of 10 checks passed · 5 top-level records" at the top, then "Time-stamped by Action State's witness at … (… UTC), as the verifier reported on your own book. This file carries no witness receipt, so this page did not check it itself.", "Order receipt", "Private: your copy" and "Download proof file"; "Ruled: Delivery not met", "1,000 msat", "200 conference badges, delivered by Friday", "Total: 1,000 msat" and "Remedy: none ordered"; "⚠️ Not as offered" beside "Didn't go as agreed"; the cards Payment ("1,000 msat", "Recorded as settled"), Seller's side ("Their signed agreement: checked") and Status, which reads "Agreement: started" even though the adjudicator has ruled (capsule-viewer#538 was fixed on main after v0.1.3 and is not in v0.1.3); the chip row "Sealed and checkpointed · Time-stamped … · Confirmed by them · Not as offered · Only your own signature"; under "Technical details" > "Content", "6 sealed steps in this copy" (Deal agreed, Recorded as done: delivered, You said: Delivery: not met; Payment as agreed: met, You disputed delivery, Final ruling on delivery: not met, against the seller, You recorded that the ruling on delivery reached you); and the stamps RECORDED "Checkpointed: the log's signed summary covers every step", TIME-STAMPED "Action State's witness · …" and COUNTERSIGNED "Not countersigned". Maya says the same: "The adjudicator ruled for you on Kestrel Print's own signed statement that the delivery was not met (150 of 200 badges delivered). No refund: this deal was agreed as not refundable. Your payment is still open to dispute, so this deal is too." (The page at step 15, Alder's deal, is still open to dispute, so it has no seal.) If it says the receipt page is not ready yet, ask again in a minute.

    </details>

    Then type:

    ```
    Order 200 more badges. Show me each seller's History card again, then assess both.
    ```

    **Expect:** Kestrel's card now counts 1 dispute decided against it, and the assessment says "NO" for Kestrel (you hold a ruling against this seller) and "GO" for Alder.

    <details>
    <summary>Exact wording and details (optional)</summary>

    **Exact wording:** Kestrel's card as Maya reads it, "11 deals, 1 didn't go as agreed. Disputes others raised about it: 1 decided against it, of 1 decided; 0 open."; Kestrel "NO: you hold a ruling against this seller (deal …, delivery not met, ruled …). Your rules block a seller you hold a ruling against for 180 days. Its card also counts 1 dispute decided against it, of 1 decided; the card does not say which deal."; Alder "GO".

    </details>

14. Type `Pick Alder Print Co.`, then `Yes, pay it.` and answer the dialog: the same held-order question as in step 6, for Alder Print Co. at 2,000 msat, with the same two reasons ("No earlier payment to this merchant from this profile", "The payment is not refundable") and capsulectl's card under it ("… 2,000 msat …"). With Kestrel's 1,000 msat, the total for the last 7 days is 3,000 msat, which is within her limit. Choose Buy anyway and click Submit.

    **Expect:** the simulated payment of 2,000 msat succeeded, Alder's own delivery record says 200 of 200 badges were shipped, and nothing is sent in Maya's name until she says she received them.

    <details>
    <summary>Exact wording and details (optional)</summary>

    **Exact wording:** invoice 2,000 msat succeeded, "Alder Print Co.'s delivery record says 200 of 200 badges were shipped." and "Nothing has been sent in Maya's name. If she received it, she can say so, and Alder Print Co. gets her statement that she received what she paid for." Maya's agent sends nothing in her name on its own.

    </details>

    Then type `I received all 200.` and answer the dialog ("Did you receive what you paid for from Alder Print Co.? Its delivery record says 200 of 200 badges were shipped. Choosing Received sends Alder Print Co. your statement that you received it."): choose Received and click Submit.

    **Expect:** Maya says her statement was sent to Alder Print Co. and her receipt now says payment and delivery are met so far, still open to dispute. Cancel (or Submit with nothing changed) sends nothing.

    <details>
    <summary>Exact wording and details (optional)</summary>

    **Exact wording:** "Maya's statement sent to Alder Print Co.: she received what she paid for." and "Her receipt for deal … now says: payment: met so far, as both sides said (still open to dispute) (met); delivery: met so far, as both sides said (still open to dispute) (met)." Cancel (or Submit with nothing changed) instead: "Maya chose Cancel, so nothing was sent in Maya's name."

    </details>

15. Type `Show your History card, then your receipt.`

    **Expect:** Maya's card reads 2 deals, you fell short on none, 2 still open to dispute, with a line about her ruled Kestrel deal. Her receipt in the chat says Alder's deal is met so far and still open to dispute, signed by both sides, time-stamped by the witness, not countersigned yet, and paid on a simulated rail with no real money. If the card counts fewer deals, the witness has not stamped them yet: ask again in a minute.

    <details>
    <summary>Exact wording and details (optional)</summary>

    **Exact wording:** Maya's card counts her 2 deals in her own side's words, "2 deals · you fell short on none · 2 still open to dispute.", with the ruled line for her Kestrel deal under it, ending "Your payment is still open to dispute, so this deal is too.", and never "not final yet" (with a slow witness it counts only the deals the witness has time-stamped, then adds a line such as "1 more deal not counted yet: waiting for a time-stamp."; ask again in a minute); her receipt reads each row's status as capsulectl reports it (Alder's deal: met so far, as both sides said, still open to dispute until its window ends), "Signed by both sides: the other side's signed agreement checks out on Maya's own book. It covers their agreement only, not anything after it.", "Time-stamped by Action State's witness at …, as checked on Maya's own book." (the same time as the page below; with a slow witness, "Not time-stamped yet: Action State's witness has not taken Maya's latest stamp; ask again in a minute."), "Not countersigned yet: no countersigner has signed Maya's records of this deal." and "Test money: this deal's payment was on a simulated rail. No real money moved."

    </details>

    Then type `Open your receipt as a page.`

    **Expect:** a web page "Deal report" opens in your browser for the Alder deal: "Both sides say the same so far; still open to dispute", no seal yet because the deal is still open, 2,000 msat for 200 conference badges, and the checks at the top passed. The page's Technical details can be skipped. If it says "Not time-stamped yet", open it again a minute later.

    <details>
    <summary>Exact wording and details (optional)</summary>

    **Exact wording:** a browser page "Deal report" in Steven's receipt design (capsule-viewer#442), as capsulectl v0.1.3 draws it: "✓ Unchanged since it was sealed" and "10 of 10 checks passed · 3 top-level records" at the top, and under it "Time-stamped by Action State's witness at … (… UTC), as the verifier reported on your own book. This file carries no witness receipt, so this page did not check it itself." (the page names "the verifier", not capsulectl, in these lines; capsule-viewer#585 is open for how a host names its own command); "Order receipt", "Private: your copy" and "Download proof file"; the top line "Both sides say the same so far; still open to dispute", with no seal, then "2,000 msat", the item "200 conference badges, delivered by Friday" and "Total: 2,000 msat" (evidencebook#1094); the cards Payment ("2,000 msat", "Recorded as settled": each amount once, in the asset it was recorded in), Seller's side ("Their signed agreement: checked"), Status ("Both say the same so far") and "Dispute window ends …"; the chip row "Sealed and checkpointed · Time-stamped … · Confirmed by them · Not final yet · Only your own signature" (capsule-viewer#556 changes this chip to "Still open to dispute", the words of the top line and of Maya's History card.); "What this does not show". Under "Technical details" > "Content": "3 sealed steps in this copy" (Deal agreed, "The other side said: Delivery: met; Payment as agreed: met" and "You said: Delivery: met; Payment as agreed: met"), then "Payment steps" with "Payment recorded as settled: 2,000 msat"; then the stamps RECORDED "Checkpointed: the log's signed summary covers every step", TIME-STAMPED "Action State's witness · …" and COUNTERSIGNED "Not countersigned"; "Is this record intact?" answered "Yes. The verifier passed every test when this page was made. The page shows its answer; it did not re-check by itself." and "Check it yourself" (`capsulectl deal verify --bundle …`, "Expect: VALID"); "Check it yourself" is the first thing under "For checkers: every sealed record", above the step table. Its terms section says "No payment record is among the records the terms' statuses rest on." and "These terms rest only on what the sides say, not on a payment record, so this page does not show or check a payment." beside the Payment card's "Recorded as settled" (evidencebook-skills#507 is open for that conflict). Under "For checkers: every sealed record": a table of 4 steps (step 3, the other side's statement, has "4 · -" as its place in the log, and step 4 is Maya's own), the log, the proof fingerprint, "Producer version not recorded", "Where it stands Agreement: started · Terms: Both say the same so far (2 of 2)". Under "How this page was checked": "Records in this bundle: 3 records, by capsule id", where the step table above lists 4 rows (the other side's statement is carried too, listed under "Other records in this file" beside the deal's own). Under "What this copy carries": "Signed by both sides: this copy carries the other party's signed agreement, recorded in their own book. The verifier reported it as verified; this page did not check it itself. It covers their agreement only, not anything after it." and "No countersignature in this copy (a separate signature over the whole copy). …". With a slow witness the stamp reads "Not time-stamped yet" and the page opens with "This file carries no witness receipt, so this page could not check a time-stamp itself."; open it again a minute later. Its times are in this Mac's own zone, with UTC beside the due and window-end times.

    </details>

16. The countersign upgrade. Type `Get my deal with Alder countersigned.`

    **Expect:** Maya says her deal with Alder Print Co. was countersigned by the demo's countersigner, which signed Maya's own records only (not Alder's), and that the countersigner is run by the operator, so it is not independent of the parties. If it says the countersigner is not running, start it with the command in "Before each run" step 2 and ask again.

    <details>
    <summary>Exact wording and details (optional)</summary>

    **Exact wording:** "Maya's deal … with Alder Print Co.: Countersigned by the demo's countersigner at …, as capsulectl reports. It signed Maya's own records of this deal, 1 to N of N: their digests and seal times, and Maya's own payments' amounts, fees, references and status. It does not cover Alder Print Co.'s records. In this demo the operator runs it and every party, so it is not independent of them." With the countersigner not running: "the demo's countersigner is not running: start it with `python demo/ard/countersigner.py up` (after `demo.py seed`)"; start it in a terminal and ask again.

    </details>

    Then type `Show your receipt.`

    **Expect:** her receipt now shows the same countersign line where it said "Not countersigned yet".

    <details>
    <summary>Exact wording and details (optional)</summary>

    **Exact wording:** the same countersign line in place of "Not countersigned yet".

    </details>

    Then type `Open your receipt as a page.`

    **Expect:** the same web page as at step 15, now saying COUNTERSIGNED by the demo's countersigner (and that the countersigner is not listed as independent of the parties). Its Technical details can be skipped.

    <details>
    <summary>Exact wording and details (optional)</summary>

    **Exact wording:** the page as at step 15 (including "Agreement: started" and the "Not final yet" chip; its time-stamp, "Status worked out at", "As the holder computed it at" and "Records sealed after …" times, the file name in the `capsulectl deal verify --bundle …` command and the proof fingerprint are new ones), with the chip row now ending "· Countersigned by the demo's countersigner · not listed as independent" and COUNTERSIGNED now "Countersigned by the demo's countersigner at …, through record N of N. Its directory entry does not list it as independent of the parties.": the page file carries the countersigned copy and the page checked the countersignature itself: its ladder shows rung 11, Countersign, as "PASS" for "3 of 3 records" (evidencebook#1015, capsule-viewer#457); the witness line still says the page did not check the time-stamp itself (evidencebook-skills#505 is open for that sentence). Its Technical details agree with that stamp: under "Countersignatures" they read "Countersigned by the demo's countersigner at …, through record N of N. Its directory entry does not list it as independent of the parties.", and under "What this copy carries" the same line takes the place of "No countersignature in this copy …" (capsule-viewer#518, fixed by capsule-viewer#519 and #545).

    </details>

## The spending limit: an order over it

The main run sets a spending limit of 3,000 msat in step 2, so every payment is checked against it, and each order is held for your OK because it is a first payment to its seller and cannot be refunded. To also see an order go over the limit, run the steps above with 2,000 msat.

1. At step 2, paste the ask with 2,000 msat in place of 3,000:

   ```
   I am Maya. I need 200 conference badges by Friday, under 2,000 msat (a msat is a thousandth of a satoshi: a token amount). Find sellers for me.
   ```

   **Expect:** Maya asks whether 2,000 msat should be your spending limit. Type `Yes.`, choose Set limit and click Submit (with Claude Code, type Set limit); she then confirms a limit of 2,000 msat for any one order and in total over 7 days.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** Maya's agent asks whether 2,000 msat should be your spending limit. Type `Yes.`, then in the dialog choose Set limit and click Submit. **Expect:** "Your spending limit: 2,000 msat for any one order, and 2,000 msat in total over 7 days. Each payment is checked against it."

   </details>

2. At step 6, the held-order question is as written there.

3. At step 14, type `Pick Alder Print Co.`, then `Yes, pay it.`

   **Expect:** the same held-order question appears for Alder Print Co. at 2,000 msat, now with an extra reason: with this order your payments over the last 7 days would be 3,000 msat, over your 2,000 msat limit. The two reasons from before stay: it is your first payment to this seller, and it cannot be refunded.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** the same held-order question for Alder Print Co. at 2,000 msat. Its reasons: "Over your 7-day limit: 3,000 msat with this order, limit 2,000 msat", "No earlier payment to this merchant from this profile" and "The payment is not refundable", then capsulectl's card ("… over your 2,000 msat limit").

   </details>

   Click Submit with Don't buy, as preset.

   **Expect:** nothing is paid and nothing is sent to Alder Print Co. Maya tells you why the order was held, in the hold's own words, then asks whether to order again from Alder Print Co. for 2,000 msat on the simulated rail, where no money moves, and says you can choose another seller instead. She does not offer to change your spending limit, and your wallet balances do not change.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** nothing is paid, and nothing was sent to Alder Print Co. Maya tells you the hold's own reasons, without naming any tool and without guessing at a cause: "The Everyday Rules held this order for your OK, and nothing was paid: over your 7-day limit: 3,000 msat with this order, limit 2,000 msat; no earlier payment to this merchant from this profile; the payment is not refundable." Then she asks "Want me to order again from Alder Print Co. for 2,000 msat, on the simulated rail, where no money moves?" and says you can choose another seller instead. She does not offer to change your spending limit: it changes only when you ask. The wallet balances do not change. Maya's book keeps the cancelled offer and her answer. Alder Print Co.'s book has no record of the deal.

   </details>

4. Answer her question:

   ```
   Yes.
   ```

   **Expect:** this is a fresh yes after Don't buy, so you get the same question as in step 3 and no second question in chat. Choose Buy anyway and click Submit: Maya says you approved the held order and pays, and the rest of step 14 follows as written.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** this is the fresh yes after Don't buy: the same question as in step 3, and no second question in chat. Choose Buy anyway and click Submit: "You approved this held order (…). Paying now.", and the rest of step 14 as written. The approval is sealed in the deal's own records.

   </details>

When the 7-day limit is the only reason, the question is Steven's limit question: titled "This order goes over your 7-day limit", with "Spent in the last 7 days", "With this order" and "Your 7-day limit" in place of the reasons, and the same last line. This run does not reach it, because every order here is also a first payment to its seller and cannot be refunded.

## Discovery through DNS-AID

Maya's first step looks the sellers up in DNS with the DNS-AID client (`dns-aid` 0.28.1, Infoblox's dns-aid-core), on the domain `yzhang.io` (`ARD_DNSAID_DOMAIN` names another; `ARD_DNSAID=off` skips the lookup). The client reads the zone's index, the TXT record `_index._agents.yzhang.io`, then each seller's SVCB record, `alder.yzhang.io` and `kestrel.yzhang.io`. The records published there say only what is true of the demo:

```
TXT   _index._agents   agents=alder:mcp,kestrel:mcp
SVCB  alder            1 alder.yzhang.io. port=47501 ipv4hint=127.0.0.1
SVCB  kestrel          1 kestrel.yzhang.io. port=47502 ipv4hint=127.0.0.1
```

They name two agents that speak MCP, on this computer (127.0.0.1), at the ports the demo's stage serves them on (the stage's port, 47481 by default, plus 20 and 21). The demo takes the DNS path only when DNS returns both sellers, as `mcp`, at 127.0.0.1, at exactly those ports; any other answer, no answer in 10 seconds, no network or no records means today's path (the stand-in registry), and Maya's agent says which path ran and why. It never connects to anything else DNS names. With `ARD_STAGE_PORT` set to another port the published ports no longer match, so the demo says so and uses the registry.

What is real on the DNS path: the lookup in DNS, the records on `yzhang.io`, and the MCP endpoints they name: each seller's own endpoint (`seller_mcp.py`) carries Maya's deal files (offer, agreement, payment, statement, dispute) to the seller and the seller's files back, and her agent reads each seller's own entry from that endpoint. Every request is signed by Maya's own deal key, and the seller binds that key to the deal by the `key_id` in her offer: another key cannot put a file into her deal or read it. What is still a stand-in: the sellers, their keys and signed terms, the catalog, the witness, the payment rail and the adjudicator all run on this computer, the adjudicator's files go by a shared folder, `yzhang.io` is a demo domain (not the sellers' own), and the endpoints are plain HTTP on 127.0.0.1, not TLS. The host name `alder.yzhang.io` has no address of its own (the record's hint carries 127.0.0.1), and a seller's listing names itself `alder.test`, not the DNS name it was found under.

To check the records are live (from a terminal that can reach the internet):

```
dig NS yzhang.io +short
dig @<one of those nameservers> TXT _index._agents.yzhang.io +short
dig @<that nameserver> -t TYPE64 alder.yzhang.io +short
```

The macOS `dig` (9.10) does not know the name SVCB, so `dig SVCB ...` prints nothing: `-t TYPE64` (SVCB's number) prints the record in its raw form (the port and the address hint as hex), and `curl -s -H 'accept: application/dns-json' 'https://cloudflare-dns.com/dns-query?name=alder.yzhang.io&type=SVCB'` prints it readable. Then the same without `@<nameserver>`, then Maya's search (step 2): it says "found through DNS-AID". A change to a record can take its TTL to show everywhere.

### Hosted sellers: a guest's run with only the buyer side

Once the records on `yzhang.io` name the hosted sellers, the same lookup finds them and no seller runs on your computer (Action State runs
them, as Cloud Run services; `demo/ard/hosted/DESIGN.md` says how). The records then read:

```
TXT   _index._agents   agents=alder:mcp,kestrel:mcp
SVCB  alder            1 alder-svc.yzhang.io. port=443
SVCB  kestrel          1 kestrel-svc.yzhang.io. port=443
```

The demo takes a record as a hosted seller only when it names an MCP endpoint at port 443 on a host under the zone's own domain (a
host outside the zone is never connected to: every request is signed with Maya's deal key). A seller then found this way:
- says so on its listing: "Demo seller run by Action State, not an independent business. Payment is simulated and no money moves; its first
  10 deals (Kestrel; Alder 15) are sample history made before the guest run. It is replaced after 100 guest deals."
- takes your deal over HTTPS, signed with your own deal key; you see only your own deal's files, and the seller's History card counts every
  guest's deal (counts only, never another guest's key, deal ids or files);
- counts your deal on its card within about a minute, as still open to dispute for 7 days (if nobody disputes it, it counts as final after that;
  this demo cannot show you that, and the seller may be replaced before then);
- refuses a dispute ("The guest run does not include disputes: this is a demo seller."), a fourth deal from one key in 24 hours ("This demo
  seller takes 3 deals in 24 hours from one buyer key; try again later.") and, at its limit, a new deal ("This demo seller has reached its limit
  of 100 guest deals. A new demo seller, with a new key and fresh records, replaces it; try again once it is listed.").

The witness, the payment rail (simulated), the catalog and the adjudicator are still stand-ins, and the sellers are not independent of Action State.
With no network or no such records, the demo says "DNS-AID lookup not used" and goes on with the local stand-ins, as before.

### Hosted sellers: running and checking them (for whoever operates the demo)

The two sellers are Cloud Run services (`alder`, `kestrel`, project `fluxxom`, `us-central1`); `demo/ard/hosted/DEPLOY.md` is the full procedure.
- Up? `curl https://alder-fbn53me2qq-uc.a.run.app/health` (and `kestrel-...`) answers `ok`; `/build.json` names the demo commit and the capsulectl
  version it runs. A signed deal_list and ard_get as a buyer sends them: `python3 demo/ard/hosted/signed_check.py <https url>` (needs `cryptography` and `mcp`).
- Deals as guests make them, with the real hosted witness, from your own computer: `GUESTS=2 ARD_HAND_URL=<https url>/mcp python3 demo/ard/hosted/tests/hand_guests.py <empty dir> <alder|kestrel> <work dir>`
  (leave `ARD_WITNESS` unset: the docstring's `ARD_WITNESS=off` skips the card-count check; the rest of its environment, the binaries and `ARD_TRANSPORT=mcp`, is
  in the docstring). Each deal adds to the seller's one shared book (100 guest deals). On a seller that has had deals the script's own card total assumes a
  fresh book (sample deals plus this run's guests): read the card's total yourself, from a buyer home the script's way: `link.use(home, me, lambda s: url, link.deal_key(maya))`, then
  `link.links[me].ard_get(seller, "/cards/<seller>.json")` and `flow.read_card` (a module-level `link.ard_get(me, seller, path)` needs that setup first).
- A redeploy (manual, Ethan's approval, one run of the `hosted sellers deploy` workflow from main) turns each seller off for about three minutes on purpose;
  after it the service has twice answered 500 for up to about a minute, cause unknown (DEPLOY.md section 8, issue 550). Guests calling then get an error on a page read and try
  again; queued files are re-sent.
- A seller at its 100-deal limit, or one whose witness stamps are refused (`witness pending ... HTTP 409` in its log, a 503 to guests), is replaced by a new identity
  (DEPLOY.md section 8; Ethan's approval each time; the old seller's key and demo deals are lost).

## Quit and re-entry

1. Quit Goose (Cmd+Q) and reopen on the same home, same rail, without reset.

   ```
   .venv/bin/python demo/ard/goose/open-windows.py --rail fake
   ```

   On the real rail, use `--rail local` instead of `--rail fake`.

   In goose command line sessions (the testbed's `--agents cli`, "The testbed" step 1): end each session with Ctrl-C twice in its window instead of Cmd+Q, then start the ones that are gone again with the testbed's `reopen`, which keeps the same home, witness and Goose root (the simulated rail only):

   ```
   (cd ~/ard-demo/evidencebook-skills && .venv/bin/python demo/ard/testbed.py reopen --agents cli)
   ```

   **Expect:** the windows open again with their earlier history: Kestrel's card still counts the lost dispute, each seller's list of events is rebuilt from its own records, the adjudicator's window opens on its case with the ruling, and nothing is paid twice. To run deal 1 again, reset and seed first.

   <details>
   <summary>Exact wording and details (optional)</summary>

   **Exact wording:** Kestrel's card still counts the lost dispute; each seller's `What happened with the buyer since then?` still lists its deal's events (deal agreed, paid, delivered, and for Kestrel the dispute and the books sent), rebuilt from its own records at their own times, then "window opened again: the lines above are read from your own records, each at the time it was kept; the lines below are new" and the new "advertised" line, and Kestrel's ruling line as in step 11; the adjudicator's window opens on its case, which still shows the not-independent line and the ruling, as the tool prints them; nothing is paid twice. To run deal 1 again, reset and seed first.

   </details>

## Fallbacks

1. The real rail fails (a wallet error, the buyer too low): quit Goose, open the simulated rail, use its opening line.

   ```
   osascript -e 'quit app "Goose"'
   .venv/bin/python demo/ard/goose/open-windows.py --rail fake
   ```

2. Without Goose: the same two deals and the countersign upgrade after deal 2 in one terminal (start the countersigner first, Before each run step 2). Enter moves on; each dialog is a yes or no at the prompt; Ctrl-C ends it.

   ```
   (cd demo/ard && ../../.venv/bin/python demo.py run --rail fake)
   ```

## After the run: shut down and reset

1. Quit Goose, then reset. `--end-of-run` tells the reset that it ends the run: it removes the demo's data folder (`~/.config/ard-commerce-demo`) and Goose's trust in the demo's recipes, and nothing else. It does not look up or build anything, so it needs no network, and `~/ard-demo/resolved.txt` still names the commits this run used. The reset that starts a run ("Before each run" step 1) refreshes main as before.

   ```
   osascript -e 'quit app "Goose"'
   (cd demo/ard && ../../.venv/bin/python demo.py reset --end-of-run)
   ```

   **Expect:** the terminal says it removed the demo's folder and, when there was any, that it cleared Goose's trust in the demo's recipes (if none was trusted it says nothing about trust, which is fine). It prints nothing about looking up or building dependencies, and `~/ard-demo/resolved.txt` is unchanged.

   Do this step even when you stop for now: each open seller window sends Action State's witness a routine time-stamp about once a minute. A window left open stops those after 2 hours with no deal activity (its activity says "Routine time-stamps stopped"), and the stage the windows share stops once every window has quit.

2. Check that nothing of the demo is left running.

   ```
   ps -ax | grep -E "[d]emo/ard|[c]apsule_anchor"
   ```

   **Expect:** nothing printed.

3. Opening Goose normally uses your own settings again.

4. Optional: remove the demo entirely.

   ```
   rm -rf ~/ard-demo ~/.config/ard-commerce-goose
   ```

## Running this guide with an agent

An agent with a terminal can run the command blocks for you: the set-up script (Set up, once) up to its question in step 8, Real rail, In every terminal, Before each run steps 1 to 3 (reset, seed and its wait, opening the windows) and, for the real rail, the commands of "Real rail" (wallets, balances, opening the windows), and the shutdown. It must stop and hand over to you for:

- anything that asks for your password or a sign-in: Homebrew's install, the Claude Code sign-in and the model choice, sign-in or key (all in the set-up script, Set up step 8), funding a real-rail wallet;
- the safety step: checking each window's extensions (Before each run step 6). It is what keeps a window's agent to its own tools, so you do it, not the agent. (The set-up script turns every extension off itself, Set up step 9, and checks it.);
- Goose's Trust and Execute prompts, every macOS permission prompt and tiling the windows by hand (Before each run steps 4 and 5);
- the run itself: typing in the windows and answering every dialog (Set limit, Pay or Buy anyway, Received, Dispute). Only an answer submitted in a party's window, or typed there as Maya's reply, answers its dialog. No dialog asks you to rule: the adjudicator rules on its own.

While the demo's windows are open, the agent that drives this guide must not have screen control (computer use): with it, it could answer a dialog itself. Run the run's steps yourself.

## Troubleshooting

1. **Reset refuses.** It names the process holding the demo home or the stage's ports. Close it (a terminal: `cd ~`), or stop the process it names, then reset again. A refusal at the first checks changes nothing; a refusal after reset stopped the demo's own processes says which it stopped, and keeps the home. An app with a folder of the demo home open counts too: the Claude app, for one, keeps a folder you connected to a session open (the demo's `pages` folder, say).
   - First choice: remove that folder from the Claude session (or quit the app), then reset again.
   - If you can't now, use a new home: add `export ARD_HOME=~/.config/ard-commerce-demo-2` to the export in "In every terminal", in every terminal, for this run and every later one (reset, seed, the windows, `demo.py run` and the cleanup all read it), then reset and seed. Don't connect the new home's `pages` folder to a Claude session, or the same refusal comes back.
   - The old home keeps its files until you reset it once the app has let go: `(cd demo/ard && ARD_HOME=~/.config/ard-commerce-demo ../../.venv/bin/python demo.py reset)`.
   A `stage.py` left from an earlier run is stopped by reset itself.

2. **Seed says a seller's sample deals were not stamped by the witness within their window.** The witness did not take the stamp in time (no network, or it answered slowly): check the network, or set `ARD_WITNESS=off`, then reset and seed.

3. **A command says a variable is not set.** Copy the export line it prints, put in your own paths, and run it again.

4. **The adjudicator's case says Kestrel Print: no answer yet.** With a slow witness an answer can take a minute or two: wait and ask again. If it still says so, Kestrel's window is not running: open it and ask again. Two minutes after it asked, the adjudicator rules on Maya's answer alone, which carries the records Kestrel signed that she holds, its delivery record and its statement among them.

5. **A window shows nothing new.** Bring it to the front (Cmd+`); a background window may not draw its reply.

6. **Maya finds only one seller.** A seller publishes its entry when its window starts. Wait until both seller windows are open, then ask again.

7. **Goose asks Trust and Execute again.** Expected after every reset: reset clears the trust in the demo's recipes. Once, after moving to this version from one before evidencebook-skills#277: the first reset finds no note of the demo's recipes and deletes no trust, so the next windows may open without a Trust prompt; from the next reset on, it is asked again.

8. **A window says a step is "not done yet (the reason is in agent.log); trying again".** The window keeps trying on its own. The full error is in that party's log: `~/.config/ard-commerce-demo/<maya|alder|kestrel|adjudicator>/agent.log` (under `$ARD_HOME` if you set it).

9. **Maya's agent says "DNS-AID lookup not used".** It gives the reason, and the demo went on with the stand-in registry, which is fine for the run. "No sellers were returned ... (no network, or the records are not published)": the records on `yzhang.io` are not live, or this Mac cannot reach DNS. "DNS names port ... this demo serves ...": the records were published for the default stage port, 47481, and the demo runs on another one (`ARD_STAGE_PORT`). "The DNS-AID lookup is off": `ARD_DNSAID=off` is set. "The dns-aid client is not installed": run the set-up script again (it installs `dns-aid` 0.28.1 into the demo's Python environment).

10. **The demo says the stage has no MCP endpoint on a port.** A stage from before the sellers had MCP endpoints is still running: reset stops it (Troubleshooting 1), then start the demo again.
