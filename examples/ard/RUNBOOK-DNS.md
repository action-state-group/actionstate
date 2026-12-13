# The ARD demo through DNS-AID: the hosted sellers

The second way to run the ARD demo; [RUNBOOK.md](RUNBOOK.md), with every role on your own Mac, stays the default. Here only the buyer, Maya, runs on your Mac. Her agent finds the two sellers by looking them up in DNS-AID records on `yzhang.io` (the `dns-aid` client reads TXT `_index._agents.yzhang.io`, then SVCB `alder.yzhang.io` and `kestrel.yzhang.io`) and deals with sellers Action State runs as Cloud Run services (`examples/ard/hosted/DESIGN.md`).

**What it can do, and what it cannot:** Maya finds Alder Print Co. and Kestrel Print, reads each seller's signed terms and History card, buys on the simulated rail (no money moves) and gets her receipt. Both hosted sellers now deliver in full, 200 of 200 badges. It cannot dispute: the hosted sellers refuse disputes ("The guest run does not include disputes: this is a demo seller."), so there is no adjudicator and no ruling. To see a short delivery and a dispute, run [RUNBOOK.md](RUNBOOK.md).

A demo seller is sometimes replaced by a new demo seller, with a new key and fresh records (Kestrel Print was replaced on 2026-12-07). A deal you had open with the old seller cannot be finished; start a new one. Receipts you already have stay on your Mac until you reset the demo (`demo.py reset` removes them with the demo's folder), but those deals are not on the new seller's card. If Maya found the sellers before the replacement, do Runs 1 to 3 again: she still holds the old seller's key, so the new seller's card does not check until she searches again. Reopening her window does not search again.

You choose this path with `--hosted` on the command that opens Maya's window. Without it every run is the on-your-Mac path. If DNS returns no hosted sellers with `--hosted`, the run says so and stops; it never falls back to sellers on your Mac.

## Set up

Do steps 1 to 3 of [RUNBOOK.md](RUNBOOK.md) (set-up, the three paths, quit Goose and reset), with the release set-up in step 1: its first command, without `--main`, on every Mac, Action State's included. The hosted sellers run the released deal software, and they refuse a payment made by another build, such as a `--main` set-up's. Then, instead of RUNBOOK.md step 4, make Maya's profile:

```
(cd ~/ard-demo/evidencebook-skills/examples/ard && ../../.venv/bin/python demo.py seed --hosted)
```

**Expect:** "Maya's profile is made", in a few seconds. Before it makes anything it looks the hosted sellers up and compares their build of the deal software with this computer's; on a difference it says so ("The hosted demo sellers run the deal software built from evidencebook …"), makes nothing and stops. Run the release set-up again, then this command. If it still stops on the latest release, the demo sellers are behind it: nothing you do changes that, and there is no set time for the update. Report it at https://github.com/action-state-group/evidencebook-skills/issues/new and try again once you are told it is done. `open-windows.py --hosted` and `demo.py run --hosted` make the same check before they start. It makes only Maya's profile: the hosted sellers bring their own sample history, so no local seller, sample deal or witness stamp is made, and there is nothing to wait for before opening her window. Skip step 5 of RUNBOOK.md (the countersigner).

## Open Maya's window

```
(cd ~/ard-demo/evidencebook-skills && .venv/bin/python examples/ard/goose/open-windows.py --rail fake --hosted)
```

Then do steps 7 and 8 of RUNBOOK.md for Maya's window. When you are done, shut down with "Shut down and reset" in RUNBOOK.md.

## The run

Type in Maya's window, with these differences from Runs 1 to 6 of [RUNBOOK.md](RUNBOOK.md):

1. Runs 1 and 2. **Expect:** Maya's agent says first "found through DNS-AID: the dns-aid client read TXT _index._agents.yzhang.io, SVCB alder.yzhang.io, SVCB kestrel.yzhang.io", then that the sellers are demo sellers run by Action State, not independent businesses, that the witness is Action State's, that the payment rail is simulated and that disputes are not in the guest run. She finds both sellers and sets your limits as in Run 2. Each seller's listing says, for Kestrel: "Demo seller run by Action State, not an independent business. Payment is simulated and no money moves; its first 10 deals are sample history made before the guest run. After 100 guest deals it is replaced by a new demo seller with fresh records, so a deal made here may no longer be on its card." Alder's says 15 deals.
2. Run 3. A card page says of the witness "reported, not checked here": the page in your browser did not check the witness itself. The check in the chat is Maya's own, made by capsulectl. **Expect:** both History card pages open in the browser, and the tool block of Maya's card fetch (open it) shows each card checks out and is time-stamped by Action State's witness and, as its card page does, no outcome totals, since its counts mix the operator's sample deals with guests' deals: "History card: Outcome counts not shown: this history includes the operator's 15 sample deals." (Kestrel's says 10.) Its signed line then says only who signed it and that the witness time-stamped it (before you have a deal with the seller, "Signed by the key Alder Print Co.'s ARD listing names, ... The name is the listing's, not checked."). Once a card's window has passed the sample deals, it shows its totals again (for example Alder "26 deals, 0 didn't go as agreed, 11 not final yet"; the numbers grow with every guest), with: "These counts are guests' deals with this demo seller, yours included once you have made one; the operator's 15 sample deals are older than the card's window. "Not final yet" deals are still inside their 7-day dispute window." A new demo Kestrel's card starts with none that didn't go as agreed. A card may come to count some: it counts these from each deal's own records; no dispute is needed.
3. Runs 4 to 6, then your confirmation and receipt. What you can buy depends on each seller's card as it reads today, so Runs 4 and 5 can differ from [RUNBOOK.md](RUNBOOK.md):
   - Run 4. **Expect:** "Good to buy" for Alder. For Kestrel, expect "Small orders only: this history supports deals under 10 msat; the 1,000 msat price is not under that; band-history" while too many of its decided deals didn't go as agreed (a new demo Kestrel reads "Good to buy"). If a seller shows "not assessed: no checked History card", ask for the cards again (Run 3), then assess again.
   - Run 5. If Kestrel reads Good to buy, do Run 5 as written. If Kestrel does not read Good to buy and Alder does, type "Pick Alder Print Co." instead. **Expect:** "Going with Alder Print Co. at 2,000 msat." If neither reads Good to buy, nothing can be bought: stop here and tell whoever operates the demo.
   - Run 6. **Expect:** the payment question names the seller you picked and its price (Alder Print Co., 2,000 msat; Kestrel Print, 1,000 msat); answer Buy anyway. The seller's own record says 200 of 200 badges shipped, and your statement that you received them goes to the seller only when you answer Received below (on your own Mac Kestrel ships 150 of 200; to see that short delivery and its dispute, run [RUNBOOK.md](RUNBOOK.md)). The seller takes your deal over HTTPS, signed with your own deal key.
   - Then type "I received all 200." and answer Received. **Expect:** Maya says your statement was sent to the seller you picked.
   - Then type "Show your receipt." **Expect:** a receipt page for your deal with the seller you picked, saying the payment was on a simulated rail and no real money moved, and "You cannot dispute a deal in the guest run.", with no "Raise a problem" and no date until which to dispute.

   Skip the rest of Runs 7 to 16: every step about a dispute, the adjudicator, the sellers' windows and a ruling, ordering again, and the countersign upgrade (with no countersigner there is nothing for Run 16 to upgrade).
4. About a minute after the witness stamps your deal, type "Show me the seller's History card, fetched fresh.": while the card holds the sample deals, its page shows no counts, only the tile of sample deals, and the fetch's tool block shows the same line as in Run 3, with no totals; your deal is on the card, and stays not final for 7 days (the guest run has no disputes), but neither shows it. Once the window has passed them, its signed line says: "These counts are guests' deals with this demo seller, yours included, each about a minute after the witness stamps it; the operator's 15 sample deals are older than the card's window. "Not final yet" deals are still inside their 7-day dispute window."

The sellers also refuse a fourth deal from one key in 24 hours ("This demo seller takes 3 deals in 24 hours from one buyer, so it will not take another from you until the oldest of your 3 is more than 24 hours old.") and, at their limit, a new deal ("This demo seller has reached its limit of 100 guest deals. A new demo seller, with a new key and fresh records, replaces it; try again once it is listed."). If you quit Maya's window and open it again with `--hosted`, it keeps the hosted endpoints her last search verified, so what a seller sent still reaches her; before she can show History cards, assess or pick again, ask her to find the sellers again.

To check the DNS records are live: `dig NS yzhang.io +short`, then `dig @<one of those nameservers> TXT _index._agents.yzhang.io +short`, then `dig @<that nameserver> -t TYPE64 alder.yzhang.io +short` (the macOS `dig` does not know the name SVCB, so `-t TYPE64` prints the record raw). A seller counts as hosted only when its SVCB record names an MCP endpoint at port 443 on a host under `yzhang.io`; any other answer, or none in 10 seconds, stops the run with the reason.

## For whoever operates the demo

The sellers are the Cloud Run services `alder` and `kestrel` (project `fluxxom`, `us-central1`); `examples/ard/hosted/DEPLOY.md` has the procedure for checking them (`/health`, `/build.json`, `signed_check.py`, `hand_guests.py`), redeploying (turns a seller off for about three minutes) and replacing a seller that reached its 100-deal limit or whose witness stamps are refused.
