# The ARD demo through DNS-AID: the hosted sellers

The second way to run the ARD demo; [RUNBOOK.md](RUNBOOK.md), with every role on your own Mac, stays the default. Here only the buyer, Maya, runs on your Mac. Her agent finds the two sellers by looking them up in DNS-AID records on `yzhang.io` (the `dns-aid` client reads TXT `_index._agents.yzhang.io`, then SVCB `alder.yzhang.io` and `kestrel.yzhang.io`) and deals with sellers Action State runs as Cloud Run services (`demo/ard/hosted/DESIGN.md`).

**What it can do, and what it cannot:** Maya finds Alder Print Co. and Kestrel Print, reads each seller's signed terms and History card, buys on the simulated rail (no money moves) and gets her receipt. Both hosted sellers deliver in full, 200 of 200 badges; a Kestrel service still on an earlier build ships 150 of 200, which you cannot dispute here (Run 3, item 3). It cannot dispute: the hosted sellers refuse disputes ("The guest run does not include disputes: this is a demo seller."), so there is no adjudicator and no ruling. To see a short delivery and a dispute, run [RUNBOOK.md](RUNBOOK.md).

You choose this path with `--hosted` on the command that opens Maya's window. Without it every run is the on-your-Mac path. If DNS returns no hosted sellers with `--hosted`, the run says so and stops; it never falls back to sellers on your Mac.

## Set up

Do steps 1 to 3 of [RUNBOOK.md](RUNBOOK.md) (set-up, the three paths, quit Goose and reset), with the release set-up in step 1: its first command, without `--main`, on every Mac, Action State's included. The hosted sellers run the released deal software, and they refuse a payment made by another build, such as a `--main` set-up's. Then, instead of RUNBOOK.md step 4, make Maya's profile:

```
(cd ~/ard-demo/evidencebook-skills/demo/ard && ../../.venv/bin/python demo.py seed --hosted)
```

**Expect:** "Maya's profile is made", in a few seconds. Before it makes anything it looks the hosted sellers up and compares their build of the deal software with this computer's; on a difference it says so ("The hosted demo sellers run the deal software built from evidencebook …"), makes nothing and stops: run the release set-up again, then this command. `open-windows.py --hosted` and `demo.py run --hosted` make the same check before they start. It makes only Maya's profile: the hosted sellers bring their own sample history, so no local seller, sample deal or witness stamp is made, and there is nothing to wait for before opening her window. Skip step 5 of RUNBOOK.md (the countersigner).

## Open Maya's window

```
(cd ~/ard-demo/evidencebook-skills && .venv/bin/python demo/ard/goose/open-windows.py --rail fake --hosted)
```

Then do steps 7 and 8 of RUNBOOK.md for Maya's window. When you are done, shut down with "Shut down and reset" in RUNBOOK.md.

## The run

Type in Maya's window, with these differences from Runs 1 to 6 and 13 of [RUNBOOK.md](RUNBOOK.md):

1. Runs 1 and 2. **Expect:** Maya's agent says first "found through DNS-AID: the dns-aid client read TXT _index._agents.yzhang.io, SVCB alder.yzhang.io, SVCB kestrel.yzhang.io", then that the sellers are demo sellers run by Action State, not independent businesses, that the witness is Action State's, that the payment rail is simulated and that disputes are not in the guest run. She finds both sellers and sets your limits as in Run 2. Each seller's listing says, for Kestrel: "Demo seller run by Action State, not an independent business. Payment is simulated and no money moves; its first 10 deals are sample history made before the guest run. After 100 guest deals it is replaced by a new demo seller with fresh records, so a deal made here may no longer be on its card." Alder's says 15 deals.
2. Run 3. **Expect:** each History card checks out and is time-stamped by Action State's witness, and its counts include other guests' deals: for example Alder "26 deals, 0 didn't go as agreed, 11 not final yet" (the numbers grow with every guest). Each card adds: "These are the seller's own counts. Its first 15 deals are sample history the operator made before this run. The other deals counted are guests' deals with this demo seller, yours included once you have made one. "Not final yet" deals are still inside their 7-day dispute window." (Kestrel's says 10.)
3. Runs 4 to 6 with the seller you pick, then ask "Open your receipt as a page." (the request of Run 13). Run 6 differs: whichever seller you pick, Kestrel Print included, its own record says 200 of 200 badges shipped, and nothing is sent in Maya's name until you say you received them (on your own Mac Kestrel ships 150 of 200; to see that short delivery and its dispute, run [RUNBOOK.md](RUNBOOK.md)). If Kestrel's record says 150 of 200, its service still runs an earlier build: Maya then says only "You ordered 200 badges." and that the guest run has no disputes, so you cannot dispute it here. The seller takes your deal over HTTPS, signed with your own deal key. Skip every step about a dispute, the adjudicator, the sellers' windows and a ruling (Runs 7 to 12 and 14 to 16: with no countersigner there is nothing for Run 16 to upgrade).
4. About a minute after the witness stamps your deal, ask for the seller's History card again: it counts your deal, which can still be disputed for 7 days, and its line now says: "The other deals counted are guests' deals with this demo seller, yours included, each about a minute after the witness stamps it. "Not final yet" deals are still inside their 7-day dispute window."

The sellers also refuse a fourth deal from one key in 24 hours ("This demo seller takes 3 deals in 24 hours from one buyer, so it will not take another from you until the oldest of your 3 is more than 24 hours old.") and, at their limit, a new deal ("This demo seller has reached its limit of 100 guest deals. A new demo seller, with a new key and fresh records, replaces it; try again once it is listed."). If you quit Maya's window and open it again with `--hosted`, it keeps the hosted endpoints her last search verified.

To check the DNS records are live: `dig NS yzhang.io +short`, then `dig @<one of those nameservers> TXT _index._agents.yzhang.io +short`, then `dig @<that nameserver> -t TYPE64 alder.yzhang.io +short` (the macOS `dig` does not know the name SVCB, so `-t TYPE64` prints the record raw). A seller counts as hosted only when its SVCB record names an MCP endpoint at port 443 on a host under `yzhang.io`; any other answer, or none in 10 seconds, stops the run with the reason.

## For whoever operates the demo

The sellers are the Cloud Run services `alder` and `kestrel` (project `fluxxom`, `us-central1`); `demo/ard/hosted/DEPLOY.md` has the procedure for checking them (`/health`, `/build.json`, `signed_check.py`, `hand_guests.py`), redeploying (turns a seller off for about three minutes) and replacing a seller that reached its 100-deal limit or whose witness stamps are refused.
