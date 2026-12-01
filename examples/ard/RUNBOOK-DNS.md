# The ARD demo through DNS-AID: the hosted sellers

The second way to run the ARD demo; [RUNBOOK.md](RUNBOOK.md), with every role on your own Mac, stays the default. Here only the buyer, Maya, runs on your Mac. Her agent finds the two sellers by looking them up in DNS-AID records on `yzhang.io` (the `dns-aid` client reads TXT `_index._agents.yzhang.io`, then SVCB `alder.yzhang.io` and `kestrel.yzhang.io`) and deals with sellers Action State runs as Cloud Run services (`demo/ard/hosted/DESIGN.md`).

**What it can do, and what it cannot:** Maya finds Alder Print Co. and Kestrel Print, reads each seller's signed terms and History card, buys on the simulated rail (no money moves) and gets her receipt. It cannot dispute: the hosted sellers refuse disputes ("The guest run does not include disputes: this is a demo seller."), so there is no adjudicator and no ruling. For those, use [RUNBOOK.md](RUNBOOK.md).

You choose this path with `--hosted` on the command that opens Maya's window. Without it every run is the on-your-Mac path. If DNS returns no hosted sellers with `--hosted`, the run says so and stops; it never falls back to sellers on your Mac.

## Set up

Do steps 1 to 4 of [RUNBOOK.md](RUNBOOK.md) as written (set-up, the three paths, quit Goose and reset, the sample history). Maya's window needs the profile the seed makes; the sellers' sample history it also makes is not used here, so you need not wait the two minutes, and you skip step 5 (the countersigner).

## Open Maya's window

```
(cd ~/ard-demo/evidencebook-skills && .venv/bin/python demo/ard/goose/open-windows.py --rail fake --hosted)
```

Then do steps 7 and 8 of RUNBOOK.md for Maya's window. When you are done, shut down with step 9 of RUNBOOK.md.

## The run

Type in Maya's window, with these differences from Runs 1 to 6 and 13 of [RUNBOOK.md](RUNBOOK.md):

1. Runs 1 and 2. **Expect:** Maya's agent says first "found through DNS-AID: the dns-aid client read TXT _index._agents.yzhang.io, SVCB alder.yzhang.io, SVCB kestrel.yzhang.io", then that the sellers are demo sellers run by Action State, not independent businesses, that the witness is Action State's, that the payment rail is simulated and that disputes are not in the guest run. She finds both sellers and sets your limits as in Run 2. Each seller's listing says: "Demo seller run by Action State, not an independent business. Payment is simulated and no money moves; its first 10 deals (Kestrel; Alder 15) are sample history made before the guest run. It is replaced after 100 guest deals."
2. Runs 3 to 6 with the seller you pick, then ask "Open your receipt as a page." (the request of Run 13). The seller takes your deal over HTTPS, signed with your own deal key. Skip every step about a dispute, the adjudicator, the sellers' windows and a ruling (Runs 7 to 12 and 14 to 16: with no countersigner there is nothing for Run 16 to upgrade).
3. About a minute after the witness stamps your deal, ask for the seller's History card again: it counts your deal, as still open to dispute for 7 days.

The sellers also refuse a fourth deal from one key in 24 hours ("This demo seller takes 3 deals in 24 hours from one buyer key; try again later.") and, at their limit, a new deal ("This demo seller has reached its limit of 100 guest deals. A new demo seller, with a new key and fresh records, replaces it; try again once it is listed."). If you quit Maya's window and open it again with `--hosted`, it keeps the hosted endpoints her last search verified.

To check the DNS records are live: `dig NS yzhang.io +short`, then `dig @<one of those nameservers> TXT _index._agents.yzhang.io +short`, then `dig @<that nameserver> -t TYPE64 alder.yzhang.io +short` (the macOS `dig` does not know the name SVCB, so `-t TYPE64` prints the record raw). A seller counts as hosted only when its SVCB record names an MCP endpoint at port 443 on a host under `yzhang.io`; any other answer, or none in 10 seconds, stops the run with the reason.

## For whoever operates the demo

The sellers are the Cloud Run services `alder` and `kestrel` (project `fluxxom`, `us-central1`); `demo/ard/hosted/DEPLOY.md` has the procedure for checking them (`/health`, `/build.json`, `signed_check.py`, `hand_guests.py`), redeploying (turns a seller off for about three minutes) and replacing a seller that reached its 100-deal limit or whose witness stamps are refused.
