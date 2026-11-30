# The ARD demo through DNS-AID: the hosted sellers

This is the second way to run the ARD demo. The first, [RUNBOOK.md](RUNBOOK.md), runs every role on your own Mac, in four Goose windows, and needs nothing from DNS; it is the default, and this file does not replace it. Here only the buyer, Maya, runs on your Mac. Her agent finds the two sellers by looking them up in DNS-AID records on the domain `yzhang.io`, and deals with sellers Action State runs (Cloud Run services; `demo/ard/hosted/DESIGN.md` says how).

**What this path can do, and what it cannot:** Maya finds Alder Print Co. and Kestrel Print through DNS, reads each seller's signed terms and History card, buys on the simulated rail (no money moves) and gets her receipt. It cannot dispute: the hosted sellers refuse disputes ("The guest run does not include disputes: this is a demo seller."), so there is no adjudicator, no ruling and no second deal that shows one. For the dispute and ruling, use [RUNBOOK.md](RUNBOOK.md).

You choose this path with the `--hosted` option on the command that opens Maya's window (below). Without it every run is the on-your-Mac path, whatever DNS publishes. If DNS returns no hosted sellers with `--hosted`, the run says so and stops; it never falls back to sellers on your Mac.

## Set up

Do "Set up, once" in [RUNBOOK.md](RUNBOOK.md) as written (it installs the `dns-aid` client too). Then "Before each run" steps 1 and 2 of that guide: the reset, then the sample history (`demo.py seed`). Maya's window needs the profile the seed makes; the sellers' sample history it also makes on this Mac is not used on this path, so you need not wait the two minutes, and you skip the countersigner that step 2 ends with.

## Open Maya's window

```
.venv/bin/python demo/ard/goose/open-windows.py --rail fake --hosted
```

## The run

Type in Maya's window. The steps and dialogs are those of "The run" in [RUNBOOK.md](RUNBOOK.md); these differ here:

1. Say the opening line, then paste the ask (steps 1 and 2). **Expect:** Maya's agent says first "found through DNS-AID: the dns-aid client read TXT _index._agents.yzhang.io, SVCB alder.yzhang.io, SVCB kestrel.yzhang.io", then that the sellers are demo sellers run by Action State, not independent businesses, that the witness is Action State's, that the payment rail is simulated and that disputes are not in the guest run. It finds both sellers and asks the spending-limit question.
2. Each seller's listing says: "Demo seller run by Action State, not an independent business. Payment is simulated and no money moves; its first 10 deals (Kestrel; Alder 15) are sample history made before the guest run. It is replaced after 100 guest deals."
3. Show the History cards, set the limit, pick a seller, pay (steps 3 to 7, with the seller you picked), then ask "Open your receipt as a page." (the request of step 13). The seller takes your deal over HTTPS, signed with your own deal key; you see only your own deal's files. Skip every step about a dispute, the adjudicator, the sellers' windows and a ruling (steps 8 to 12, 14, 15).
4. About a minute after the witness stamps your deal, ask for the seller's History card again: it counts your deal, as still open to dispute for 7 days (if nobody disputes it, it counts as final after that; this demo cannot show you that, and the seller may be replaced before then).

The sellers also refuse a fourth deal from one key in 24 hours ("This demo seller takes 3 deals in 24 hours from one buyer key; try again later.") and, at their limit, a new deal ("This demo seller has reached its limit of 100 guest deals. A new demo seller, with a new key and fresh records, replaces it; try again once it is listed."). The witness, the payment rail (simulated), the catalog and the adjudicator are stand-ins.

If you quit Maya's window and open it again with `--hosted`, it keeps the hosted endpoints her last search verified.

## What the DNS lookup does

Maya's first step looks the sellers up with the DNS-AID client (`dns-aid` 0.28.1, Infoblox's dns-aid-core) on `yzhang.io`. It reads the zone's index, the TXT record `_index._agents.yzhang.io`, then each seller's SVCB record. The live records read:

```
TXT   _index._agents   agents=alder:mcp,kestrel:mcp
SVCB  alder            1 alder-svc.yzhang.io. port=443
SVCB  kestrel          1 kestrel-svc.yzhang.io. port=443
```

The demo takes a record as a hosted seller only when it names an MCP endpoint at port 443 on a host under the zone's own domain (a host outside the zone is never connected to: every request is signed with Maya's deal key). Both sellers must be hosted ones; any other answer, or no answer in 10 seconds, stops the run with the reason.

To check the records are live (from a terminal that can reach the internet):

```
dig NS yzhang.io +short
dig @<one of those nameservers> TXT _index._agents.yzhang.io +short
dig @<that nameserver> -t TYPE64 alder.yzhang.io +short
```

The macOS `dig` (9.10) does not know the name SVCB, so `dig SVCB ...` prints nothing: `-t TYPE64` (SVCB's number) prints the record in its raw form, and `curl -s -H 'accept: application/dns-json' 'https://cloudflare-dns.com/dns-query?name=alder.yzhang.io&type=SVCB'` prints it readable. A change to a record can take its TTL to show everywhere.

## Running and checking the hosted sellers (for whoever operates the demo)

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

