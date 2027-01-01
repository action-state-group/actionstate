# deal skill

An agent skill ([SKILL.md](SKILL.md)) and the `capsulectl deal` command group
behind it. Before an agent pays, books, signs or shares on a user's behalf, it
checks the step against what the user asked and who they are really dealing
with, and shows the difference.

Invocation is advisory, not enforced. The check seals what was asked,
proposed, approved and done, and the host elects to call it; its `pause`
verdict is advice to the host, not a lock. It holds an action only where the
host runs `deal check` from a pre-action hook. Without one:

- **`deal audit-host`** ([AUDIT-HOST.md](AUDIT-HOST.md)) reads the host's own
  execution records, the tool calls of the agent and of every sub-task it
  started, and lists each consequential action that has no deal record, with
  what it cannot see printed on its face. It does not depend on the agent
  remembering anything.
- **`deal check` writes the approval text.** Every check returns
  `approval_text`: what, who, the amount, the rail, what the check found, the
  check time and when it goes stale. An agent that asks the user with that
  text has run the check.
- **The skill is written as procedures** (purchase, sale, disclosure,
  cancellation, dispute) whose final-review step is `deal check`. The
  trigger is the action, never the counterparty: a retail checkout from a
  known merchant at a fixed price is in scope. This helps once the skill is
  in use; it does not make the host invoke it.

## How an x-deal-v1 deal goes

capsulectl-deal writes x-deal-v1 deals by default. A deal is between two
parties, each keeping its own book on its own device; records go between them
as files the user sends, and the other side keeps each with `deal receive`.
In order:

1. **Offer.** One side runs `deal offer` and sends the file; the other keeps
   it with `deal receive`.
2. **Admission.** Each side decides on the other with
   `deal admission evaluate --admit` and seals that with `deal admit`.
3. **Intent.** Each side seals what its user asked (`deal note --kind intent
   --opening FILE`), and the journey and the user's pick as notes.
4. **Agreement.** The side the offer was sent to runs `deal agree` first;
   the offerer receives that, agrees, and sends its own back. Each side
   checkpoints right after its agreement.
5. **Final review.** `deal check` before every point of no return, the
   user's answer sealed with the card they saw.
6. **Acts.** A payment is `deal settle --sent` before the rail, then `deal
   settle --status` when it answers; what was received is a payee leg; a
   delivery is `deal perform`. `deal statement` says how each row went, and
   `deal dispute` takes a row to the agreement's referee.
7. **Reading it.** Once the cadence has checkpointed the book, `deal
   settlement` and `deal report` read it; `deal report --share counterparty --bundle`
   writes the copy for the other side.

The x-deal-v0 sections below (Commands: legacy x-deal-v0, the receipt page,
Records: the x-deal-v0 profile, cancel-by dates) describe the legacy version,
which a deal already open keeps and [LEGACY-X-DEAL-V0.md](LEGACY-X-DEAL-V0.md)
covers. The demo is `scripts/run-demo.sh` (below).

## Commands: x-deal-v1

All commands take `--profile deal` and print one JSON object (`deal list`
without `--json` prints lines). `--help` on each gives every flag.

| Command | What it does |
|---|---|
| `deal init --dir DIR [--no-witness] [--materiality FILE\|builtin:neutral]` | Creates the profile: its store, signing and checkpoint seeds (mode 0600) and its cadence log. Prints `public_key`, the key the other side names in an offer's `to`. |
| `deal offer --input FILE --out FILE [--counter-to OFFER] [--item-ref REF]` | Seals your offer and writes the file to send. Prints `deal_id` and `offer` (its digest). An offer with `"to": null` is to a party that keeps no signed records: nothing to send. When selling, `--item-ref` is the user's own name for the single item: see [Sale](references/sale.md). |
| `deal offer cancel OFFER --out FILE` / `deal offer decline OFFER --out FILE` | Withdraws your offer, or declines one sent to you, before the deal starts; writes the file to send. |
| `deal receive FILE [--item-ref REF]` | Keeps a file the other side sent (an offer, a decline or cancellation, an agreement, a statement, a payment leg, a dispute, a stamp proof) and says whether it counts yet. Seals nothing. |
| `deal verify --capsule FILE` | Checks, offline, the file that `deal offer`, `deal offer decline` or `deal offer cancel` writes (yours, or one you were sent), as `deal receive` does before keeping it: the signature, and that the record in the file is the one that was signed. Prints `verified`, `sent` (`offer`, `decline` or `cancellation`), `record_type`, `deal_id`, `signer` and a `note` (it does not say the other side has seen or agreed to it); exit 1 when it does not verify. `deal verify` with no input says what to run: a deal profile keeps a separate log for each deal, so there is nothing to check as a whole; write a deal's copy with `deal report --deal ID --bundle FILE`, then `deal verify --bundle FILE`. |
| `deal admit --deal ID --input FILE` | Seals your admission decision (`capsulectl deal admission evaluate --admit FILE`) for the deal; only `"admits_deal": true` is accepted. |
| `deal note --deal ID --kind intent --input FILE [--opening FILE]` | Seals what the user asked; the deal's first intent carries `--opening`. Other kinds on x-deal-v1: `searched`, `options`, `recommended`, `chose`, `couldnt`, `message`, `claim`, `evidence`, `change`, `disclosure`, and `approval` (`--check CHECK_ID --choice OPTION --said WORDS --shown-card FILE`, optionally `--shown-options JSON`). |
| `deal agree OFFER --out FILE [--intent DIGEST]` | Seals your agreement as the first record of your deal book and writes the file to send. The side the offer was sent to agrees first; the offerer agrees once it holds that agreement. On your own offer to no key, you agree alone, at once. With no `--intent`, it cites the deal's opening intent when that is sealed: on a deal where you are the buyer, that intent names the seller (its key, and its name and domain from the opening's `who`, sealed only as commitments). Seal the opening before you agree: an agreement is sealed once, so one sealed before the opening does not cite it. With `--intent`, the agreement cites that intent instead, and names a seller only if that intent does. The name is what you recorded, not proof of who the seller is, and only your own copy may carry it. |
| `deal check --deal ID --input FILE` | The final review: seals the snapshot, compares it with what was asked and agreed, and returns `proceed`, or a `pause` or `deny` with its card. A pay check carries `payment_ref`. `--summary` prints only the card, its options and the ids, leaving the long `rules`, `materiality` and `differences` blocks in the sealed record; run every check you may show the user with it. |
| `deal settle --deal ID --sent --check CHECK_ID --payment-ref-type TYPE` | Before the handoff to the rail: checks the payment and counts it as in flight. Seals no leg. A card checkout is `--payment-ref-type x-deal-v1.merchant_order --payment-ref-origin ORIGIN`. |
| `deal settle --deal ID --check CHECK_ID --status settled\|failed --out FILE` | When the rail answers: seals your payer leg and writes the file to send. For an order at a test shop, `failed` is refused when the shop has the order, and when that is not known it needs the person's own word that it has none: `--no-order "WORDS"`. |
| `deal settle --deal ID --received N --receive-fee N --status S --payment-ref-type T --payment-ref R [--payment-ref-network N] --out FILE` | What you received: your payee leg (`--payment-ref-network` on x402). `--reverses LEG` makes a leg a refund of a leg of your own book; `--supersedes LEG` replaces an earlier observation. |
| `deal shop open --origin ORIGIN` | Makes a private folder for one ordinary web shop and prints its id, `hold`. One folder is for one shop and one deal. |
| `deal shop fetch --hold HOLD PATH` | Reads one address of the shop, keeps what the shop sent to this tool exactly as received, and prints the kept file. Sends no cookie of the held cart, and goes where the shop sends the reader on within the same shop. Once a deal is recorded it reads the front page, links of the pages it read here and addresses the person gave (at a test shop also the product list), and asks about any other. An address in a message filed in a deal is asked about before and after, unless a page read here links it or it is the front page of a seller you have an earlier deal with. |
| `deal shop cart --hold HOLD [--add ID --quantity N] [--check CHECK_ID]` | Test shop only (a host that is `localhost` or ends in `.localhost`, on this machine): adds an item, reads the cart and prints the item, article number, quantity, total and currency. With `--check` it compares the cart with that pay check, and exits as a pause when they differ. An article number may be digits alone: once `deal shop seal` has sealed the cart, that number for that item is not read as a phone number or a private value. One that reads as a card number is refused at the pay check. |
| `deal shop seal --hold HOLD --deal ID` | After the deal's first intent: ties the folder to the deal and seals every kept answer in it. Later answers are sealed as they come. |
| `deal shop order --hold HOLD --check CHECK_ID --input FILE` | Test shop only, after `deal settle --sent`: places one simulated order, reads it back and compares it with the check. `FILE` holds `billing_address` and `shipping_address` only. Prints `result` (`placed_and_paid`, `different`, `not_paid_yet`, `refused_by_shop`, `unknown` or `not_ordered`) and `next`. Run again, it never orders twice. |
| `deal shop browser --hold HOLD --chrome PATH [--headless] [--shop-port N]` | Test shop only, for a shop whose page offers its checkout as tools to an agent (WebMCP): starts a browser for this one purchase and records its tabs and submits until it closes. Run it in the background and leave it running. Work in the one tab it opens, at the printed `debugging_address`: a second tab ends the right to submit there. |
| `deal shop page --hold HOLD [--tab ID] [--check CHECK_ID]` | Test shop only: reads the checkout through the page's own tool and keeps what the tool returned. With `--check` it compares it with that pay check, and exits as a pause when they differ. An answer with payment data is not kept, and the output and the deal say so. |
| `deal shop submit --hold HOLD --check CHECK_ID [--tab ID] [--review N --yes "WORDS"]` | Test shop only, after `deal settle --sent`: reads the checkout again, compares it and submits it through the page's own tool. Prints `result` (`placed`, `review`, `person_finishes`, `different`, `unknown` or `not_ordered`) and `next`. After `review`, ask the person and run it again with their words in `--yes` and the number they were shown (`answer`) in `--review`; when something else than the compared parts has changed since, it shows the review again. It submits at most twice for one check, never after a lost or unclear answer. The person's yes holds for the page's whole answer: a page whose answer has something that changes at every read, such as an expiry time, is asked about again each time and gets no second submit. |
| `deal perform --deal ID --act ACT --check CHECK_ID --observed HOW --out FILE` | An act other than a payment (a delivery), on a passing commit check. |
| `deal statement --deal ID --statement ROW=VALUE --out FILE` | How a row went: `met`, `not_met` or `cannot_tell`. |
| `deal dispute --deal ID --row ROW --out FILE [--forum F] [--withdraw]` | Disputes a row before the agreement's referee, or takes it back. |
| `deal tick` | The checkpoint cadence's poll. Prints `state` (`ticked` or `not_due`) and `due`. Schedule `cll checkpoint cadence --wait-up-to 5m` every 5 minutes (Setup). |
| `deal settlement --deal ID` | Each payment row's check over both sides' legs you hold, as your records read it now. |
| `deal report --deal ID [--bundle FILE] [--out FILE] [--share counterparty --to NAME]` | Each row's status, read at your last checkpoint. A missing checkpoint is made on this computer and nothing is sent; `witnessed` says whether a witness has signed for it. `--bundle` writes an Evidence Bundle; `--share counterparty` makes it the copy for the other side, put on record first; `--out` seals the report. |
| `deal list [--json] [--since D] [--until D]` | Every deal in the store with its state; read-only. |
| `deal audit-host --executions FILE` | The daily check of host actions (below). |
| `deal pin [--materiality FILE\|builtin:neutral\|""] [--rules-checker FILE\|""]` | Replaces or clears an existing deal profile's materiality predicate or legacy rules checker (the user's to run, never the agent's); a check-plugin pin is changed with `profile update --rules-checker`. |
| `deal sample pay`, `deal sample over-limit` | One check result without a purchase: a scripted DEMO sample under the rules `asg/everyday/0.4.0`, within the sample's limit (passes) or over it (asks). No payment is made, no network or model is used, and nothing is kept: it runs in a temporary store. |
| `deal sample never-arrived [--ending silence\|refusal\|refund] [--out DIR]` | A scripted DEMO lamp that is paid and never arrives, from a shop that keeps no records: the check and your yes, the simulated payment, your statement that it did not arrive, then the shop's silence, its refusal (kept as your note) or a refund you record, and the shop's copy. Simulated money; nothing is sent; nothing is kept without `--out`. |
| `deal doctor` | Checks the profile's materiality pin: a notice when none, the predicate's digest when good, exit 3 when it cannot be read or changed since pinned. |
| `deal set-version x-deal-v1 --migrate` | Moves a store made before x-deal-v1 was the default to the new layout, once, keeping a backup. The user's step: never run it yourself. |

## Commands: legacy x-deal-v0

| Command | What it does |
|---|---|
| `deal init --dir DIR [--no-witness] [--materiality FILE\|builtin:neutral]` | Creates a SQLite deal profile: store plus signing and checkpoint seeds, each mode 0600, and the profile's cadence log. The public witness is configured by default. `--materiality` pins the materiality predicate its checks evaluate, by digest: a file, or `builtin:neutral`, the one capsulectl ships (see EvidenceBook's [`dealprofile/x-deal-v0/materiality-predicate/`](https://github.com/action-state-group/evidencebook/tree/v0.10.0/dealprofile/x-deal-v0/materiality-predicate); change it later with `deal pin --materiality FILE`, the user's to run); without one, every attribute the agent picked pauses a check. |
| `cll checkpoint cadence [--wait-up-to D]` | The checkpoint cadence's poll. Schedule it every 5 minutes with `--wait-up-to 5m` (or every D with `--wait-up-to D`); a run with no tick due publishes nothing new. When a tick is due (every 5m, give or take 1m, by default), cuts every live deal's checkpoint locally, appends to the cadence log (see Witness cadence) and publishes its checkpoint to the witness; retries any delivery still pending once its backoff has passed. Deal steps never publish. Only `deal tick` sends right away: with `--now`, or with `--unless-scheduled` while no schedule is running. |
| `deal open`, `deal sale new`, `deal sale export`, `deal sale bundle`, `deal sale unpost`, `deal sale close` | Removed (evidencebook#1279): no new x-deal-v0 deal or sale starts, a sale's listings can no longer be posted or taken down, and a sale is no longer closed, bundled or exported. An x-deal-v0 deal capsulectl-deal v0.1.4 or earlier opened keeps every command below. Of a sale it opened, `deal list` lists the sale and its buyer threads, each thread goes on as a deal, the sale's own log takes no more steps, and `deal verify --bundle` verifies a sale bundle written before. A sale's listings stay as last recorded: a thread's `offer` or `commit` check carries the classes of the listings recorded live. |
| `deal note --kind message\|claim\|evidence\|change --input FILE` | Seals what happened. A message may carry `sent_at`, the platform's own time for it, sealed beside the time it was noted. |
| `deal check --input FILE [--summary] [--stale-after 15m] [--picker-unknown] [--received CARDS.json] [--history FILE --counterparty-key HEX --checkpoint-key HEX]` | Seals a snapshot of what is about to happen, asks the four questions, seals the result, returns `approval_text`, the one block to show (on a pause, also as `card`, the text the answer is sealed against), with the check time and when it goes stale (`--summary` leaves out the long `rules`, `materiality` and `differences` blocks). Each finding of the user's rules in `rules.findings[]` carries `words`, the finding in the card's words (a limit as the card says it, with what a period's total comes to; a failed price row with its amounts), for a host to print instead of wording it; the words are shown, never sealed. `--picker-unknown` is for a caller that does not know who picked what the recorded request does not name: those attributes are listed as `picked_unattributed`, not `picked_by_agent`, and said only as "I have no record that you named …"; the check pauses as without it. Without the flag, an attribute the user's own words contain but the recorded request does not name is listed the same way. When the pinned checker is `guard check`, or `check --emit external-check-result/v0` as the setup page pins it, and reports which earlier act a repeat matched, `rules_matched_deal` names that earlier deal for the user alone; it is never sealed or shared. Where the user sells, an offer's snapshot may name the buyer's message it answers (`answering`, that message's capsule id); an offer before any buyer message is sealed as answering no proposal. `--received` is for a host: a JSON array of cards it received about the counterparty (at most 64, 1 MiB; the profile must pin a rules checker). The sealed rules come from a run given no cards; when that run was evaluated, a second run given them is read for its one-line `notice` alone, returned as `rules_notice` (or `rules_notice_unavailable` and why), never stored, sealed or shared. `--history` is for a host too, on an x-deal-v1 deal: the counterparty's stapled `history_card/2`, verified under exactly one `--counterparty-key` (from the host's deployment policy, never from the History) and `--checkpoint-key` (the key its checkpoints are signed by) before anything runs, then handed to the run whose rules are sealed as `received_history`. A History that does not verify refuses the check, and nothing is sealed. A staple that answers no request of ours (a published commitment) reaches the checker with `request_binding: "NOT_PRESENT"`: it was not made for this deal and can be replayed, so a ruleset weighs it accordingly. |
| `deal note --kind approval --check ID --choice OPT [--said WORDS] [--shown-card FILE] [--shown-options JSON]` | Seals the answer to a check: the user's, with their words, or else the card's (`agent_card`). `--shown-card` commits to the exact card text shown, which must be the check's. `--shown-options` (a JSON object of option id to the label the host showed, such as `{"hold":"Don't buy","proceed":"Buy anyway"}`) seals those labels beside the card's option ids, so the record says what the person saw; the card's own labels are the default, a label for an option the check did not offer, an empty or over-long one, or one label on two options is refused. Cuts a checkpoint. |
| `deal note --kind approval --check INTENT_ID --choice confirm_limits --said WORDS` | Seals the user's confirmation of the limits an intent proposed: a new version of their limits, naming the previous one. Cuts a checkpoint. |
| `deal note --kind platform_approval --check ID --platform P --mechanism M --displayed-text TEXT [--user-text TEXT] [--observed-at T] [--amount-minor N --currency C]` | In a typed deal, records an observation of another platform's own approval interaction for the checked action: what it displayed and the user's text it returned (each by commitment), when, and the amount it stated. It authorizes nothing and never answers the deal check; the action lists it beside the user's authority, as a scope mismatch when it stated another amount. |
| `deal note --kind acceptance --check ID --words TEXT [--channel C] [--observed-at T]` | In a typed deal where the user sells, records that the other party accepted the offer that check covered: the exact offer (its proposed action), when, on which channel, and their words by commitment. Only the latest offer, once made, can be accepted; a later offer supersedes it. It authorizes nothing by itself: a seller's `commit`, or giving out an address, needs an accepted latest offer with no change of details since. |
| `deal note --kind dispute --row ROW --words TEXT` | The buyer disputes one row of the seller's terms on a deal, once, before any ruling. Prints `dispute_digest`. |
| `deal note --kind ruling --row ROW --finding for_buyer\|for_seller --referee NAME --dispute-digest D --copy FILE --copy FILE` | The referee's one ruling, after `terms-result --check` over both parties' copies. Cannot be changed once sealed. Prints `ruling_digest`; the receipt reads `Ruling <12 hex> on "<row>": found for the buyer`, and the History card's `disputes` tally counts it. |
| `deal note --kind act --input FILE` | Seals what the agent did and whether a passing check or approval covered it. |
| `deal close --input FILE` | Compares what was delivered with what was agreed: `completed`, `mismatch` or `open`. Cuts a checkpoint. A sale's buyer thread closes as any deal does, and its sale is left as it was. |
| `deal note --kind intent --input FILE` | Seals a change to what the user asked. It may lower the limit or drop actions; a higher limit or a new action is only a proposal until the user confirms it. |
| `deal note --kind evidence --email FILE [--key-record FILE]` | Seals an email about the deal (raw RFC 822, headers intact) with the DKIM key records read from DNS at that moment, checks the signature, and cuts a checkpoint. See [Emails on a deal](#emails-on-a-deal). |
| `deal note --kind evidence --input FILE` with `obligation` | Seals a cancel-by date (a trial that becomes paid, a renewal, the end of free cancellation, a payment on a date) with its source: an email (with `--email`) or a page snapshot. Cuts a checkpoint. |
| `deal deadlines [--deal ID] [--ics FILE] [--remind-days N] [--all]` | Lists open cancel-by dates (on an open deal, or CARRIED AT CLOSE on a closed one) and open deals against their expected close date, for one deal or every deal in the profile, as JSON; `--all` adds resolved, cancel-sealed and passed dates; `--ics` also writes the open ones as a calendar file with reminders for the host's scheduler. Records, never enforces. |
| `deal close --carry-open-obligations` | Closes a deal whose cancel-by date is still open: the close seals the open dates, and they stay open after it. |
| `deal note --kind evidence --object FILE --object-type TYPE [--octets as-transmitted\|jcs] [--headers FILE]` | On a buyer's deal kept on a book: seals an object the user holds (one the other side sent) by its SHA-256 only, in the settlement-records wrapped-object shape, with the carrier headers it arrived with as a salted commitment. The octets and headers stay on this device. `--object-digest HEX` seals a digest the user was given, without the object. See [A held object](#a-held-object). |
| `deal verify-object [--step N] [--object FILE] [--headers FILE] [--out DIR]` | Checks a held object, and its headers, against what its step sealed; `--object` and `--headers` check other copies. `--out` writes the held bytes back out exactly. Without `--deal`, `--object FILE --digest HEX [--octets jcs]` checks an object against the digest in a record you were given. Exit 1 when it does not match. |
| `deal email-lookup [--allow yes\|no --said WORDS [--services HOSTS]]` | Keeps the person's one answer to whether an email's sender may be looked up on the internet. Without options it prints the answer kept, and the question where there is something to ask. A yes needs `--services`, as the printed command gives them; a no that takes a yes back doesn't. Without a yes, `deal note --email` files nothing (unless `--key-record` supplies the key and the person has not said no) and `deal tick` leaves held emails waiting. |
| `deal verify-email [--step N] [--email FILE]` | Re-checks a sealed email offline, against the key records sealed with it. `--email` checks another copy, which must match the sealed bytes. Exit 1 when it does not verify. |
| `deal verifier-statement --deal ID [--step N] --out FILE` | Re-checks a sealed email's DKIM signature, over the full sealed message and against the key records sealed with it, and only when it passes writes a statement signed by the profile's own key: the signing domain, the message date when the signature covers it, the digest the deal record already seals, the key records' digest and when it was checked. No email, header value or selector is in it. Refused when the check fails, when there is no signature, and when the key record was supplied by hand. The statement is checked by the holder's own tool, so it is no more independent than the holder's own seal; what it adds is a smaller disclosure. |
| `deal verify-statement FILE [--key HEX]` | Checks a verifier statement's signature offline and prints what it states as V's statement. It cannot re-check DKIM (the statement carries no email) and says so. The statement names its own key: only `--key` (the holder's public key) checks that it is the holder's, and without it the result says the key is not matched to any holder. Exit 1 when it does not verify. |
| `deal checkpoint status --deal ID` | Read-only: the deal log's latest checkpoint (`id`, the SHA-256 of its signed statement; `at`; the `mmr_size`, `entries` and `root` of the log head it covers), the log's `log_entries`, and the checkpoint's witness state as stored (`not_configured`, `scheduled`, `pending`, `witnessed` or `unverified`). It never seals, cuts a checkpoint or contacts the witness, and works on a `read_only` profile. A deal with no checkpoint yet has `checkpoint` and `witness` `null`. |
| `deal disclosures --deal ID [--record DIGEST]` | Read-only, for your own reading only. Lists what you shared of the deal, of either version: the sealed disclosure record of each shared copy, each with its `disclosure_record` digest, its `sequence` on the deal's disclosure log and the `log_id`; and each History holding the deal that you wrote for someone else (`written_for`, and `payments`: whether it carries the payment amount and reference; for a History written by an earlier version, `payments` says that this cannot be told). The History card, agreement and settlement files are not listed. `--record` picks one record by the digest a share printed. Seals and writes nothing. The output is never a share: do not put it in a file you send. |
| `bundle --deal ID [--out FILE]` | The deal's Evidence Bundle, your own copy: not the file `deal report --bundle` writes, which also carries the sealed report, the orders a check paused and the documents you kept (the whole deal from its own log, `deal/<deal_id>`, with any witness receipt held on the deal's own checkpoint; since u225 no copy carries the cadence chain, which would show your shelf's position and cadence). Nothing withheld, nothing on record. |
| `deal list [--json] [--since DATE] [--until DATE]` | Read-only: one line per deal in the store (a sale and its buyer threads included). `--json` adds each deal's plain summary, its `result`, its `reconcile` (`null` until the deal has a verified sealed terms Result, which is "not reconciled", never false; then `counterparty_half_held`, `halves_conflict` (null when unknown) and `at`) and its `say` (the deal's line for "show my receipts", from the wording pack, with no id). `--since`/`--until` pick the deals with a step in the range, each as it stood at the range's end; with `--json` they add the range's totals and who was told what ([A period](#a-period-deal-list---since---until)). |
| `deal history --deal ID [--deal ID ...] --out FILE --to WHO [--audience history\|keep] [--with-payments]` | One file, a History, holding the deals you pick (ids from `deal list`) for someone who was in none of them; `--to` names who it is for and is sealed as the selection's `recipient` (keep takes no `--to`). Each deal is its history copy: every record's payload withheld, so each record shows only its time and, for an act, its effect's status. A paid deal's copy, x-deal-v0 or x-deal-v1, also carries each payment's amount and payment reference: in a History for someone else such a deal is refused, and no file written, unless you pass `--with-payments` (tell the holder what the file would carry, and pass `--with-payments` only after they say yes), and the History's page then says the file carries them; a deal whose payment reference names a shop (a merchant order, with the shop's domain and order number) is refused even then (`--audience keep`, your own copy, carries them). A deal's outcome and its acts' action classes sit in payloads beside the other party's details and are not proven: `verify --bundle` says `"not_proven": ["outcome", "action_class"]` on a VALID History. The pick is sealed, signed by your key, on a log of the History's own (`deal-history/<nonce>`), so it carries nothing of any other History; no deal's log is written, and each deal stops at its latest checkpoint, its selection entry sealing how many steps came after (`steps_after_checkpoint`). `recipient` and `steps_after_checkpoint` are your own word: verify lists them as `holder_stated`. A share's copy of one deal, for someone in it (`deal report --share`), is refused for a History; `--audience keep` is your own copy, never one to send. A History shows that the holder of one key picked these copies; it does not prove that key's holder made the deals. An x-deal-v1 deal is carried as its deal book's withheld form at the book's latest checkpoint (each record's time and header digest, never a payload), its selection entry naming the book and the header of your agreement, which a checker ties to the deal id; it is picked once your agreement is sealed, and refused with `--audience keep` (your own copy is `deal report --deal ID --bundle FILE`). Check a History with `capsulectl deal verify --bundle FILE`. |
| `disclose --deal ID --share counterparty --to WHO --out FILE` | For an x-deal-v0 deal only (an x-deal-v1 deal answers "not served for x-deal-v1 deals yet"; for one, share a copy with `deal report --share counterparty --to WHO --bundle FILE`). A bundle file for someone else: a share, exactly as `deal report --share` (see [Sharing a copy](#sharing-a-copy)). The copy withholds what that reader may not see, the final bytes pass the share gate, and the share is on record on `deal/<deal_id>/disclosures` before the file is written. A deal is not shared as a link: `permalink --deal` refuses and names the report file to hand over instead. When the deal closed as received, this copy for the counterparty also carries `field_openings`: the openings of the final close's amount and currency, so the other party can run `deal terms-result`. The command's output says whether the copy carries them and, when it does not, why. Neither a report page, the user's own bundle, nor a `deal respond` answer carries them; a `deal respond` requester is checked by nothing. |
| `deal export --output FILE` | Writes the sealed x-deal-v0 records (no raw values) as one JSON array. |
| `deal report [--html FILE]` | The three-part report: what you asked, what the agent did, anomalies on either side. `--html` writes it as one local page that checks itself. In a typed deal (`--records typed`) it adds an Authority block for each action: every layer it relied on, in order, with its time (your request, the rules check's DO or ASK with its reasons, your own approval, a platform's own approval as observed, and what was done), never collapsed into "you approved". The block is in your own copy (the page and the email), not in a shared one. |
| `deal report --email FILE [--bundle FILE]` | Writes the receipt as a ready-to-send email (.eml, no sender or recipient) for the agent host's own email tool: a plain and a static HTML body that read on a phone, with `receipt.html` and `bundle.json` attached. `--bundle` writes the Evidence Bundle for `capsulectl deal verify --bundle`. Nothing is sent by capsulectl. |
| `deal report --bundle FILE --withheld` | On an x-deal-v1 deal: writes the withheld form of your deal book's bundle, the file you ask a countersigner to sign with `capsulectl countersign request --bundle FILE`. It carries your deal book's records as signed Capsules, including your operator name, the book's log id, each record's time and digests, and each payment you recorded (amount, fees, payment reference, status; never the preimage) ([COUNTERSIGN.md](COUNTERSIGN.md) lists every member), with the checkpoint and its proofs, and none of their other contents, the report or the other side's records. See [ASSURANCE.md](ASSURANCE.md). |
| `deal countersign --bundle FILE --directory DIR [--entry FILE]` | Verifies (and with `--entry`, attaches) a countersignature you already hold over this deal's bundle (on an x-deal-v1 deal, the `--withheld` one), keeps it with the deal, and names its rung; a self-countersignature is shown as NOT INDEPENDENT. Sends nothing. See [COUNTERSIGN.md](COUNTERSIGN.md). |
| `deal report --from-bundle FILE --directory DIR` | Renders the receipt from that same bundle file, so a countersignature covers what it shows. Every receipt names its countersign rung; without one it says "Not countersigned". |
| `deal audit-host --executions FILE [--approvals FILE] [--from T] [--to T]` | Reads the agent host's execution records (tool calls of the agent and its sub-tasks, in the format in [AUDIT-HOST.md](AUDIT-HOST.md)) and lists each consequential action that has no deal record, with what the pass cannot see. Seals nothing; exits 3 when anything is unrecorded. `deal reconcile` is its former name, which still runs it with a warning for one release. |
| `deal terms-leg --amount ATOMIC --content-digest SHA256 --out FILE [--asset CAIP19 --asset-scale N] [--ephemeral]` | The buyer's side of a sale: writes the buyer's terms leg (what the buyer agrees to pay and expects to receive) as a bare signed Capsule file, the file `deal note --kind payment_received` and `--kind delivered` answer with `--terms`. `--amount` is in the asset's atomic units (170000000 is 170 USDC); the asset defaults to Base USDC. It is signed with the selected profile's key, or with `--ephemeral` by a key made for the run and thrown away (no profile needed). It reads and writes no deal store, seals nothing in a book, and does not overwrite `--out`. The file is checked as a terms leg before the command returns; the output gives its `capsule_id`, which the buyer's later legs name as `terms_ref`. |
| `deal rules-result --deal ID --check CHECK_ID` | On an x-deal-v1 deal: one check's rules as an Evidence Result, one claim per rule of the check's pack that applies to the action, replayed from what the pinned rules check read at the time, so later changes to your limits do not change it. It is sealed on the deal's private rules book, `deal/<deal_id>/rules`, which no copy of the deal carries and no verb shares. A second run returns the sealed Result. A check whose rules were not evaluated, to which no rule applies, or that kept no input prints `no_result` and why. |
| `deal terms-result --deal ID --response RECORD --openings FILE --out FILE` | Reconciles your final close of a deal with the counterparty's under the Deal Reconcile Contract (`ec:deal-reconcile@1`), and writes an Evidence Result with two claims: both closes commit to the same amount, and to the same currency. The counterparty's close is read from the copy you recorded (`deal request --response`, `--response` names it). Its terms are opened with the `field_openings` of the counterparty's `disclose --share counterparty` file (`--openings`), and nothing else is read from that file. Without the openings, both claims are not evaluable. `--from`/`--to` set the period (default: the two closes' recorded times). The Result names the counterparty's signing key as its peer. The Result is sealed, before the file is written, on the deal's results book, `deal/<deal_id>/results`, which is never the deal's own book, so no copy of the deal carries it. The output names the record and whether it is sealed, pending witness or witnessed. A run equal to the newest sealed Result in all but `generated_at` is a retry and seals nothing new. |
| `deal terms-result --deal ID --share counterparty --recipient WHO [--record ID] --out FILE` | Writes the bundle of one sealed terms Result (default: the newest) for the counterparty. It discloses that Result only, passes the share gate, carries no witness chain (u225), and is on record as a share on `deal/<deal_id>/disclosures` before the file is written. |
| `deal terms-result --deal ID --response RECORD --check RESULT [--openings FILE] [--sent FILE]` | Checks such a Result against the inputs given, and writes nothing: `equal`, `differs` (exit 5), or `cannot_reproduce` (exit 2) when the inputs it needs are not held. The Result names its two closes by digest, and the closes read must be exactly those. It does not record which openings were carried, or a coverage declaration, so when the counterparty made the Result, `--sent` is the disclose file you handed them, and your openings are read from it only. A `differs` says the Result is not the recompute of these inputs, not that a claim is false. `result build` does not seal these Results, and `result open` lists their claims as not recomputed. A third party both parties name can also check a Result from each party's own disclose file, with no deal store; see `deal terms-result --help`. |
| `deal report --html FILE --share counterparty --to WHO` | A copy for someone else. It leaves out what that reader must not get, and seals a disclosure record of the share before the file is written. |

Each step is a Capsule in the profile's store. Each deal has its own
checkpointed log (`deal/<deal_id>`) in the same SQLite file, and each step
cites the one before it (`chain.parent_capsule_id`, relation `follows`). On
every read, each step's signature, payload binding and chain link are
verified again, so a dropped or edited step is reported as a conflict.

The SQLite file is an evidencebook **shelf**: one evidence book per deal, each
book its deal's own log.
- A deal opened since is a book. Each step is a record the profile seals
  itself, and its Capsule carries the record header the book assigned
  (`evidence_record_header`, see the profile's `PROFILE.md`). Each copy's report is
  a signed Capsule on no log, carried in the copy and bound to the deal's
  checkpoint, so the deal's log never shows when it was shared; a deal whose
  log already holds a report keeps sealing them there.
- The step's local event (raw values and the nonces of its commitments) is a
  salted field commitment, and its opening is kept in the profile's artifact
  store.
- A deal opened before keeps its own log, its index rows and its step path,
  and reads as it always did. One store holds both kinds.

Concurrent writers (sub-agents) are serialized by a lock file beside the
store, which the shelf holds. `deal` commands run on Linux and macOS.

**Upgrading a store a released build wrote.** The first deal command that
writes, or that opens the store for writing, such as `deal tick` or
`deal note`, moves it onto its shelf, once. A read-only command (`deal list`,
`deal checkpoint status`) never moves a store: on one not yet moved it refuses
and says to run a deal command on the writable profile first. The move:
- Prepared steps are recovered, and the cadence continues from the released
  build's ticks and due time.
- Every existing deal stays as it is.
- A released build can still run on the moved store. The next command finds
  what it wrote and takes it in. Other changes in this release make going
  back unsafe, though: back up first, and see "Before you upgrade" in the
  CHANGELOG.
- A deal profile needs its checkpoint key. Without one, every deal command
  refuses and names `profile update --checkpoint-signing-key-file` and
  `--checkpoint-trusted-key`.

## Local rules

The four questions (asked, same who, same terms, claims and recourse) plus
these fixed safety rules:

| Rule | The verdict is `pause` when |
|---|---|
| `payee_or_contact_changed` | a payee, name, website, phone, email, reply address or profile differs from first contact |
| `irreversible_rail` | paying by Zelle, wire, gift card, crypto, or another rail with no chargeback |
| `pay_before_seeing` | a purchase is paid before the item was seen |
| `verification_code_request` | the counterparty asked for a verification code |
| `off_platform_early` | the counterparty asked to move off the platform |
| `domain_recent` | the counterparty's website is under 90 days old |
| `credentials_requested` | the action is sharing a login or code |
| `first_disclosure` | a share names a class of the user's data (`disclosing`) never given to this counterparty before |

Unverified claims and non-refundable terms are listed on the card but do not
make the verdict `pause` on their own.

**Pause on the recipient, not the field.** A share check that names what it
gives (`"disclosing": ["name","email","address"]`) is judged by who receives
it: the first time a class goes to a counterparty, the check pauses, naming
them and the class; a class given to them before is a note and no pause. It
does not ask whether the user named the share in their words: an address
typed into a merchant's delivery form for the tenth time never pauses, and
an address sent to a stranger always does. A `share_contact` check must name
what it gives. The disclosure is noted when the form is filled, before it is
sent: a class going to this counterparty for the first time that no check
the user approved named is held there (nothing is sealed, `"proceed":
false`, exit code 7), so leaving a class out of the check is no way around
its first telling. Every share check names who receives it,
`"disclosing_to": "counterparty"` or `"other"`; nothing defaults. An approval
covers a telling only to the party its check was about: a check names
someone other than the counterparty with `"disclosing_to": "other"` and a
`recipient` carrying a mechanical identity,
and an address approved for the seller is held when it is noted for a
courier. A repeat class the check did not name is sealed and flagged.

**Counterparty memory.** Who the user has dealt with, and what each was
told, is read from this device's own store across all deals: every deal's
opening and every sealed disclosure. A counterparty is known by mechanical
identities only (the website's registrable domain, an email address, a
phone number, a marketplace profile id, a reply address), never by name.
When either side has a per-party identity (an email, a phone, a profile id,
a reply address), only those decide: every seller on a marketplace shares
its domain, so a second seller there is a stranger. On a marketplace (the
deal's channel, or a known marketplace host such as facebook.com, ebay.com
or craigslist.org) the domain is never an identity. Elsewhere the
registrable domain decides only when it is all both sides have, as for a
merchant known by its website. The memory lives in this profile on this
device: a new or reinstalled profile has none, so every counterparty is
first-time. Its first pause says so once ("This profile has no record of
earlier counterparties yet, so everyone is first-time; this settles after
your first deals") and keeps the pause. A
counterparty with no earlier deal gets "First time dealing with …" on the
card. A check seals only rule tokens from the memory (`first_disclosure`,
`first_time_counterparty`, `repeat_disclosure`), never a name or a value.

If you know the seller's full DNS-AID name, also set who.profile_id to it,
in lowercase with no trailing dot, in the opening and in every check. Two
sellers that share an email, phone or relay address still read as one party.
A seller you dealt with before without profile_id reads as a new party in
the first deal that sets it, unless the earlier deal shares its email, phone
or relay address. Later deals match it, unless the deal that set it was
cancelled with `offer cancel --unsent`.

## What leaves the machine

Content never leaves the machine. By default, one thing does: a checkpoint of
hashes, once a tick.

- **Witness (on by default; `deal init --no-witness` turns it off).** See
  "Witness cadence" below, and [ASSURANCE.md](ASSURANCE.md) for how it differs
  from a countersignature. The witness sees hashes, a checkpoint size and a
  time, never content. The size of each send shows how many parts of your
  record changed since the one before, and each deal is one part or more, so the
  witness can tell that something was recorded in those minutes, and how many
  of your deals it touched, but not what it was. A few steps also add a stamp
  with its own time, off the schedule: agreeing a deal with someone who keeps
  signed records too, ruling on a dispute, and completing a purchase while the
  scheduled task isn't running. The stamp goes to the witness with the next
  send, and from it the witness can see when such a step happened, and count
  them. Only `deal tick` sends right away: with `--now`, or with
  `--unless-scheduled` while no schedule is running.
- **Remote checker (optional).** When `CAPSULE_DEAL_CHECK_URL` is set
  (HTTPS, or HTTP on loopback), `deal check` sends `POST /v1/check` with minimal fields: deal type, action,
  website domain, amount, currency, rail, refundable, website age, and the
  local rule ids that fired. Never message text, names, contact details or
  card numbers. `CAPSULE_DEAL_CHECK_TOKEN`, if set, is sent as a bearer
  token. The checker can only add differences. A remote pass never clears a
  local `pause`, and after 2 seconds, or on any error, the local rules decide
  alone.

## Witness cadence

Checkpoints are checkpoints of a log at a size, not a registration of each
record: the witness never receives a record, a record id or a deal id. And
no deal's own log is ever published. If it were, the witness would learn how
many deals there are (one log each), when each starts, and how many steps
each has. Instead the profile has one cadence log (its `log_id`), and its **checkpoint
cadence** (`cll checkpoint cadence`, scheduled) publishes on time alone:

- A tick is due at the previous tick plus `cadence.interval` (default `5m`)
  moved by a random amount within `cadence.jitter` (default `1m`). Deal
  activity never brings a tick forward. A few steps add a stamp off the
  cadence, which goes with the next send: `deal agree` with someone who keeps
  signed records, `deal ruling`, and a completed purchase when no schedule is
  running. Only `deal tick` sends right away: with `--now`, or with
  `--unless-scheduled` while no schedule is running. Nothing else reaches the
  witness: a core write on a deal profile (`publish`, `cll append`,
  `cll checkpoint publish`) is refused.
- A tick is published when the poll runs at or after its due time. Schedule
  `cll checkpoint cadence --wait-up-to 5m` every 5 minutes: each run waits,
  with the store unlocked, for every tick due inside its window and publishes
  it on time, so the jitter survives the scheduler's grid. A run with no tick
  due sends the witness nothing, except a retry of a delivery still pending
  once its backoff has passed. A run stays alive up to its `--wait-up-to`: on a
  host that caps how long a scheduled job may run, schedule more often with a
  matching smaller value. Without `--wait-up-to`, a scheduled run publishes on
  the scheduler's grid, which hides the jitter and can push a tick to a later
  run.
- In a legacy x-deal-v0 store, at a tick every **live** deal's checkpoint is cut locally and becomes a
  leaf of a fixed-depth (16) Merkle tree, with a fresh random salt at a fresh
  random position.
  - A deal stays live until it has finally closed and a witnessed tick holds
    its last checkpoint. A later write, such as evidence after the close,
    makes it live again. A sale opened before evidencebook#1279 takes no more steps:
    one already closed leaves once a witnessed tick holds its last checkpoint,
    and one still open stays live, since no command closes it any more.
  - The tree always holds as many leaves as there are logs the profile ever
    had (its deals, its sales and its deals' results books), plus one, made
    up with filler leaves. So the tree says nothing about how many are live.
    A results book ends with its deal.
  - The tree's root is appended as exactly one entry of the cadence log, and
    the cadence log's checkpoint is published.
  - Ticks happen whether or not anything happened.
- In an x-deal-v1 store there is no tree: each scheduled send appends one entry
  for each record book or journal that changed since the last one, plus the
  stamp's own.
- So in an x-deal-v1 store the size of each send shows how many parts of your
  record changed since the one before, and each deal is one part or more
  ([capsule-evidence#1206](https://github.com/action-state-group/capsule-evidence/issues/1206)
  asks for padding). A legacy store's log grows by one entry per tick. Padding
  or not, it does not remove what the cadence itself shows (that the
  device was on to run a tick). A stamp made on demand adds an entry at its
  own time, which the witness sees and can count. In a legacy store with `cadence.pad_bucket` above 1, each tick
  also appends Evidence Layer padding records (`record_type: "padding"`,
  only a fresh random value) until the leaf count is a multiple of it. The
  padding is never an action and never counted, and nothing that reads a
  deal reads it.
- A witness that is slow or down never stops a deal. The delivery stays
  pending and is retried by a later poll once its backoff has passed,
  or by hand with `capsulectl --profile deal deal tick`, which retries
  pending deliveries whether or not a tick is due. A run without
  `--wait-up-to` (by hand, `--now` included) does not wait out the
  backoff for a delivery that reached the witness but got no answer in
  time (`witness_timeout`): it sends it again, at most once a minute. A
  witness that could not be reached keeps its backoff, and so does a
  scheduled run. They go oldest first,
  since the witness takes a checkpoint only after its predecessor, and a
  run stops at the first one that gets no receipt and has not failed for
  good (one failed for good is passed over, and the witness decides on the
  next without it). A run without
  `--wait-up-to` also stops once it has spent `--deliver-for` (5s by
  default) on witness requests: a request still running then is ended and
  recorded as `witness_timeout` (no answer within this run's budget, which
  a healthy witness can also miss), and none starts with under 2s left; each row
  it did not send is listed in `pending` with `not_tried_this_run: true`
  and its stored reason, for a later tick. Each `pending` row names the
  stamp that holds its checkpoint as `tick` (absent for a checkpoint no
  tick holds), and carries `http_status`, the HTTP status the witness
  answered the delivery with (`0` means no HTTP answer was recorded: not
  tried, not reached, timed out, or a receipt that came back and failed the
  cadence check), and `permanent`, whether the delivery is never sent
  again (capsule-cli's `WitnessNotRetried`), so a host does not read
  the pending text. `delivered_ticks` lists each delivered checkpoint as
  `{"checkpoint", "tick"}` in `delivered`'s order, so a stamp `deal agree`
  or `deal ruling` cut and a later tick delivered keeps its number. With
  `--wait-up-to`, these describe the last poll only.
- A delivery whose request never reached the witness (refused, unresolved,
  timed out before connecting, or stopped by a proxy) is reported as "pending: network consent
  needed, or no network", in the poll's output and on the receipt: on an
  agent host that asks before network access, that is what a missing grant
  looks like. Ticks run unattended, so choose "Always allow this site" for
  the witness's site, not "allow once". That grant covers the site and all
  its subdomains: for the default witness, witness.agentactioncapsule.org,
  it covers agentactioncapsule.org and every subdomain of it. The message
  names the site for whichever witness the profile uses, and
  `capsulectl doctor --check-witness` says the same.
- A delivery that reached the witness but got no answer in time is reported
  as "pending: the witness was reached but its answer did not come in time,
  so the witness or the network to it is slow" (reason `witness_timeout`).
  It is tried again on a later capsulectl run, after a wait that grows up
  to an hour; do not ask for a network grant for it.
  `capsulectl doctor --check-witness` reports `timed_out: true` when its own
  probe reaches the witness and gets no answer in time.
- A delivery refused with HTTP 403 is reported as "pending: the request was
  refused (HTTP 403), by the witness or by a network gate on this host",
  with the same standing-grant text (reason `refused`): a host's network
  gate can answer 403 in the witness's place, so the text never claims
  the witness refused. It is tried again on a later capsulectl run, after a
  wait that grows up to an hour, and a delivery an
  earlier build stored as failed for good after a 403 is retried at the
  next tick.

A deal is **not witnessed at the moment it happens**. Its receipt says
"Sealed, witness pending" until the next tick of the checkpoint cadence has carried its
checkpoint to the witness and a receipt has come back; only then does it say
"Witnessed". How long that is depends on the profile's cadence
(`cadence.interval`, give or take `cadence.jitter`; 5m and 1m by default),
and the receipt names the profile's own and the longest wait it allows, for
example "within about 7m (every 5m, give or take 2m)". The states, as
the receipt and `deal report` name them: **scheduled** (not yet in a tick),
**pending** (in a tick, no receipt back yet; both read "Sealed, witness
pending"), **witnessed** and **unverified** (a witness receipt is held but does not verify under the witness the profile names now, such as a tampered receipt, one signed by another key, or a witness key rotated since the receipt was verified (while the deal is still open it is witnessed again once the new witness signs a later tick; a closed deal stays unverified); the report says the receipt did not verify, and the rung stays self-attested).

A step sealed after the last witnessed tick does not undo what the witness
holds: "steps 1 to k of n" are witnessed through the earlier checkpoint, and
the rest are sealed on this device, witness pending, until a later tick
carries them. Of the ticks that hold a deal checkpoint, the newest whose
receipt verifies is used, so a later tick still waiting for its receipt
never hides an earlier one that came back. Every `deal report`, plain JSON
included, names its rung.

A copy written since u225 (evidencebook#958) carries no cadence chain: the
chain shows your shelf's position and cadence, which no copy discloses. Its
rung is then self-attested unless it carries a witness receipt on the deal's
own checkpoint, and the report says in attributed voice what your own
profile reports ("Your own profile reports this checkpoint witnessed by ...,
as capsulectl reported from your own book"; for a deal witnessed through an
earlier checkpoint, the steps it covers). That line is in your own output
only, never in a copy, its page or its email. A copy written before u225
carries the whole chain: the deal checkpoint's leaf, its salt and position,
the 16-hash path, the cadence entry's inclusion proof, the cadence
checkpoint (signed by the same key as the deal checkpoint) and the witness
receipt, plus, witnessed in part, the earlier checkpoint and its consistency
proof; `capsulectl deal verify --bundle FILE --witness-directory
DIRECTORY.json` still checks every link.

## A period: `deal list --since --until`

`deal list --since 2026-10-01 --until 2026-11-01 --json` reads a period from
the receipts already sealed. It seals nothing, writes nothing and adds no
evidence. A Statement for the period is this list, the owner's copy of the
deals in it (`deal history --audience keep --deal ID ...`, each `deal` it
lists; a sale has its own copy), and a page over both. The copy is the
user's own and is never sent by default.

- **The range.** `--since` is inclusive and `--until` exclusive. Each takes a
  date, which is the start of that UTC day, or an RFC 3339 time with its
  offset, for a period in the user's own zone
  (`2026-10-01T00:00:00-07:00`). Either may be left out. An unreadable
  date, or an `--until` not after `--since`, is refused.
- **Which deals.** Every deal or buyer thread with a step sealed in the
  range, and every sale with a step in it or a buyer thread listed. Each is
  read as it stood at the range's end, from its steps before `--until`: a
  deal received after the range is `open` in it.
- **Money.** Per currency, never converted, and only from steps sealed in
  the range: what acts paid out, a cancellation's fee included; what acts
  returned (a cancel reversing a pay); and, for each buyer thread of a sale
  closed as received in the range, the price its close sealed (the
  delivered price, else the agreed one, as `deal terms-result` reads it).
  That price is what was agreed, not money observed arriving.
- **Who was told what.** For each disclosure class, the number of distinct
  recipients told it in the range, and how many of them were a seller the
  user bought from, a buyer the user sold to, or someone else. A recipient
  is known as the counterparty memory knows one: an email, a phone, a
  profile id, a relay address or a merchant's own domain. One known only by
  name is a different recipient in each deal; someone else with no identity
  is a different recipient in each telling. Recipients linked by a shared
  identity are one, and a deal's counterparty is one recipient within that
  deal. One told in more than one role counts once in each, so no role's
  count exceeds `recipients`. It counts `disclosure` steps; a copy handed
  over with `deal report --share` is not counted. It carries classes and
  counts only, never a value or a recipient's name, and lists every class,
  so `0` says no one was told it in the range.
- **Checks.** Every check sealed in the range, in any deal, sale or buyer
  thread, counted in two ways: once by its verdict (`pass`; `pause`,
  where the check asked the user first; `deny`), and once by what the
  profile's rules answered:
  - `evaluated`: the rules checker answered every rule it measures (a rule
    the ruleset only declares is not one);
  - `partly_unanswered`: the rules ran, but a measured rule, or the overall
    result, came back `not_evaluable`;
  - `not_evaluated`: a checker is configured but gave no answer that could
    be used (for example it failed, or reported another ruleset than the
    one pinned);
  - `not_configured`: the profile has no rules checker;
  - `not_applicable`: no rules checker runs on the check, pinned or not (a
    sale's listing post, sealed before posting was removed, which always
    asked);
  - `unrecorded`: a check sealed before checks recorded the rules.

  Each set of counts adds up to the number of checks. `rulesets` counts the
  `evaluated` and `partly_unanswered` checks by the ruleset the checker
  reported, so a mid-period upgrade shows as two. A re-check is another
  check.
- **Anomalies.** The agent's steps sealed in the range that went wrong, one
  key per kind (all but the last are anomalies `deal report` lists as the
  agent's):
  - `skipped_check`: an act with no check in force: none, a stale one, one
    made before the details changed, an act taken before a statement the
    user asked the agent to make first, or a seller's commit with no
    accepted offer or on terms other than the accepted offer's.
  - `acted_against_answer`: an act the user had said not to go ahead with.
  - `unsealed_approval`: an act without a go-ahead in force: no answer, the
    go-ahead was already used up, or the only answer was the agent's own.
  - `differs_from_check`: an act other than what was checked (`deal
    report`'s `asked_vs_did`).
  - `unapproved_disclosure`: a disclosure no approval covered.
  - `unapproved_representation`: something the agent told a buyer about the
    sale that no check or approval covered (sealed anyway, since the words
    may already be said). The seller's own `deal report` lists each as an
    agent-side anomaly of this kind; a shared copy carries none.

  Each act, disclosure or claim counts once, in the range it was sealed in. A
  check's pauses are in its verdict, and steps the other party took are not
  counted.
- **Whose view.** The output is the user's own, like `deal list --json`:
  each row's `summary` names the counterparty and repeats the user's words.
  `totals` and `disclosures` carry no name or value.

With `--json` and a range, the output is one object (without a range it is
the array it always was):

```json
{
  "since": "2026-10-01T00:00:00Z",
  "until": "2026-11-01T00:00:00Z",
  "deals": [ { "deal_id": "deal-…", "kind": "deal", "state": "closed", "result": "bought", "summary": { "…": "…" } } ],
  "totals": {
    "deals": 5,
    "sales": 1,
    "outcomes": { "bought": 2, "sold": 1, "called_off": 1, "not_chosen": 0, "open": 1 },
    "money": [ { "currency": "USD", "spent_out_minor": 627, "refunded_in_minor": 0, "sold_for_minor": 190000 } ],
    "checks": {
      "verdicts": { "deny": 0, "pass": 3, "pause": 1 },
      "rules": { "evaluated": 3, "not_applicable": 0, "not_configured": 0, "not_evaluated": 0, "partly_unanswered": 0, "unrecorded": 1 },
      "rulesets": [ { "ruleset_id": "asg/everyday/0.3.7", "definition_digest": "c1ce…", "checks": 3 } ]
    },
    "anomalies": { "acted_against_answer": 0, "differs_from_check": 0, "skipped_check": 1, "unapproved_disclosure": 0, "unapproved_representation": 0, "unsealed_approval": 0 }
  },
  "disclosures": [ { "class": "address", "recipients": 4, "to_sellers": 3, "to_buyers": 1, "to_others": 0 } ]
}
```

- `since`, `until`: the bounds in UTC (RFC 3339, with any fraction of a
  second given), `null` when not given.
- `deals`: the rows `deal list --json` gives, in deal id order. A deal's
  `result` is `bought` or `sold` (closed as received, by the user's side),
  `called_off` (closed with nothing received), `not_chosen` (the other side
  was not chosen) or `open`; a sale has none, since its threads carry theirs.
- `totals.deals` and `totals.outcomes` count deals and buyer threads;
  `totals.sales` counts sales. `money` has one entry per currency, in order
  (`""` for amounts sealed with no currency);
  `sold_unpriced`, when present, counts sold threads with no price sealed.
- `totals.checks` and `totals.anomalies` are always given on a range, with
  every key and its `0` (`rulesets` is `[]` when none ran), so a missing
  member means a capsulectl that does not count it, never zero. Keys are in
  name order; `rulesets` is in `ruleset_id`, then `definition_digest`,
  order. A verdict or rules answer this list does not name is counted under
  its own key, never dropped.
- `disclosures`: one entry per class, in class order.

## Report

`deal report` reads the sealed steps into four parts:

1. **What you asked**: the user's exact words, from the opening step.
2. **What the agent did**: every check (and the user's answer to it), every
   action and the close, in order. A check states what the user asked for
   and what the agent picked for them, apart ("(you asked for: item …; the
   agent picked, not you: size …)"), as the approval text does, so a choice
   the agent made never reads as the user's.
3. **What your agent told whom**: every sealed disclosure, in order: what
   kind of thing (phone, address, pickup location, a login, ...), to whom,
   when, and the sealed approval that covered it, or that none did. The
   user's own copy shows what was given; a shared copy names only the kind
   of thing and the fact, never the value, and names the recipient by role.
   It lists what the agent sealed as told; a telling it never sealed is not
   in it.
4. **Anomalies**, on either side:
   - agent side: `asked_vs_did` (tried something not asked, or did something
     other than what was checked), `skipped_check`, `unsealed_approval`
     (went ahead without a sealed proceed), `unapproved_disclosure` (told
     someone about the user with no covering approval),
     `unapproved_representation` (the agent told a buyer something no check
     or approval covered; the seller's own report only);
   - counterparty side: `changed_identifier`, `channel_hop`,
     `deadline_pressure`, `code_request`, `domain_recent`,
     `unverified_claim`, `delivered_differs`.

   Every cause a check flagged is an anomaly, in the card's own words
   (read from the check's sealed differences, the same source as the card):
   besides the kinds above, `terms_changed`, `recourse_changed` (payment
   method or refundability changed since agreed), `irreversible_rail`, and
   on the agent side `pay_before_seeing` and `credentials_requested`. When a
   check restates an item read from an earlier step (a changed payee, a
   code request), the two are one item that expands to both steps.

The report also lists the errand's `journey`: each move in order (asked,
searched, showed options, recommended, couldn't, switched, chose, paused,
told, paid, ...), who made it (`user`, `agent` or `other`), its label in the
profile's wording pack, the pack `key` and the `values` it was filled with.
The user's own page shows it as "How it went", one row per move saying who
moved. Its sealed report keeps each move's
key and facts only, never a pack's words, and the page words them from the
same pack `deal report` used; a shared copy carries no journey.

Every item lists the steps it was read from. `--html FILE` writes the report
as one local, self-contained page, built on this machine: nothing is hosted
and no link is minted. The page embeds an AAC Evidence Bundle of the deal's
own log (every step, its membership proof, the chain back to the opening
step, the signed checkpoint) in capsule-viewer's emitter shell, with
capsule-viewer's page runtime, which bundles agent-action-capsule's own
browser verifier (`go/pageruntime` in the capsule-viewer Go module, pinned
by its digest). Each item expands to
its steps, and a step's line is shown only if the verifier matched its record
against the step's seal; the words shown come from this device's local
store. If a byte was changed, the page says "This report did not verify"
instead. Message text appears only when an anomaly cites that message.

The page's witness line reads the cadence chain a copy carries, which only a
copy written before u225 does: the page's runtime checks that chain's
receipts under the reader's own witness list, and reads "missing" when the
copy carries no chain, as every new copy does. The holder's own witnessing is
in the report's `assurance`, never on the page. A receipt on the deal's own
checkpoint, when a copy carries one, is not read by the page; the email
states no witness of its own and points the reader at `capsulectl deal
verify --bundle FILE --witness-directory DIRECTORY.json`, which checks both
kinds against a witness directory the reader chooses. Making a report never
contacts the witness.

The page and the email both say, on their face, "This receipt covers this
one exchange. It is not a record of everything the agent did." They also say
that what was asked, proposed and approved is sealed where it happened, while
what the agent did is the agent's own report unless an independent
source is attached; today the report
attaches none for what the agent did.

The page also has a **What this does not claim** block: it is
tamper-evident, not non-repudiation; it records what the agent reported; it
does not prove the merchant shipped. It names its countersign rung: "Not
countersigned" unless the file carries a countersignature that capsulectl
verified, and NOT INDEPENDENT for one by the producer's own key or a key that signs a record in the bundle (see
[COUNTERSIGN.md](COUNTERSIGN.md)). And it gives one command anyone can run on
the file, offline: `capsulectl deal verify --bundle receipt.html` (`verify
--bundle` reads the page's embedded bundle). `deal report` prints the scope
line as `scope`.

### Sharing a copy

**Which verbs check a deal page.** The plugin's page writers refuse a copy
whose deal section does not verify: `deal report --html` (with `--share` too),
`deal note --kind act --html` and `deal close --html`.
An x-deal-v1 `deal report --bundle` (with `--share` too) refuses a copy whose
standalone report does not verify. The core's generic verbs (`capsulectl
presentation list`, `presentation build`, `bundle --html`) read no deal
section, so they can build a page for a copy whose deal, or nested deal,
fails. `capsulectl presentation build`, `presentation list` and `bundle` no longer check deal sections; check a deal copy with `capsulectl deal verify --bundle` or the deal plugin's page verbs. On capsule-cli rc47 those core verbs refused such a page;
on rc50 the page lists each deal kind as not interpreted by its checks
(capsule-cli#624 tracks an optional reader for them).

`--html` alone writes the user's own copy (audience `keep`: nothing withheld). To
hand a copy to someone else, name the reader:

```sh
capsulectl --profile deal deal report --deal ID --html receipt.html \
  --share counterparty --to "the shop's support desk"
```

`--share` writes the page alone. `--email` and `--bundle` are the user's own
copy, with nothing withheld, so they cannot be combined with `--share`.

| Audience | What the copy carries |
|---|---|
| `keep` (default) | Nothing withheld. No disclosure record: it is the user's own copy. |
| `counterparty` | Amounts, rails, timestamps and digests only, and what the other party already holds: the item, the amount (`paid` where the user buys, net of what came back; `agreed` where the user sells, from the offer the buyer accepted) and the order number a signed merchant email confirms, sealed in the copy's report as `item`, `amount` and `order_id`, each only for the counterparty of the copy's leg and absent when the deal has none. An item that holds a withheld detail the deal knows (an address, a name, a payee, a contact or a card that the deal itself holds, a code, a condition, a limit, or a number of four digits or more, which the gate reads as a possible code) stays out, and the list of what the copy leaves out then names it. The check matches the private values the deal itself holds; it does not find a personal name that is only written inside an item name ("mug engraved for Sarah Jones"), so a copy that carries the item name says so in `share.item_name_notice`; an amount whose digits equal a private number stays out too, so the copy is still written; where the user sells, also the typed records' vocabulary (a check's disposition, an approval's authority, the actions a task allows). No home address, no names, payees or contact details, no card or payment identifiers, no verification codes, no message text, no claim text or sources (except, where the user sells, the agent's own statements to the buyer: its claims of condition, warranty, refund terms or delivery, opened when they hold none of the user's private details), none of the user's own words, and not the user's bounds, whichever side they are on: a buyer's spending limit or a seller's floor (a record that carries a bound is withheld; the floor is only ever sealed as a commitment; the merchant section leaves out an "approved" amount that is only that limit; the gate refuses either bound as the field, or as money in free text, in any written form (`$1,700.00`, `1.700,00 €`, `USD 1 700`, `1.7k dollars`, "lowest is 1700"), compared by value, unless it equals the asked price or an amount paid; a structured amount, such as the close's, is shared by its field's rules even when it equals a bound; a message the agent writes, or a seller's agent claim, that states either is refused before it is sealed). |

A sealed record is disclosed whole or not at all, so a shared copy withholds
every record holding a string it may not carry. That record still verifies:
it shows as WITHHELD, and its place in the log is still proven. The deal
section is rewritten for the reader from fixed words, amounts and rails.

Both the scrubber and the gate read text in the same plain form:

- Escapes are decoded, nested ones too: percent-escapes, HTML character
  references and `\uXXXX` escapes (surrogate pairs included).
- Characters that draw nothing are removed. These are the format characters
  (Cf: zero-width characters, the soft hyphen, the bidirectional controls)
  and the other default-ignorable ones, such as the Hangul fillers U+115F,
  U+1160, U+3164 and U+FFA0.
- NFKD is applied and every nonspacing mark (Mn) is dropped: `Làrkspur`,
  `Laŗkspur` and `73̧9142` read `Larkspur` and `739142`.
- Every decimal digit of any script becomes the ASCII digit of the same
  value: `٧٣٩١٤٢` and `७३९१४२` read `739142`.
- Letters are matched through the TR39 confusables skeleton, from Unicode's
  official `confusables.txt` (version 18.0.0). The file is vendored
  unmodified in `third_party/unicode/`, with only its mappings compiled in
  (`internal/deal/confusables_table.go`, generated by
  `scripts/genconfusables`). A test checks the file's digest and
  regenerates the table. Refresh both with `scripts/update-confusables.sh
  VERSION`. TR39 skeletons are
  case-sensitive, so each character is read as written, lower-cased and
  upper-cased, and a match takes any one reading at each position:
  `Larkspսr`, `ᏞᎪᎡkspur` and `SPRINGFIELD` all read as the place.
- A non-ASCII prototype takes one step through case to the ASCII letter
  that a case variant of it, or of a character mapped to it, has as
  prototype, so `Larᴋspur` reads `Larkspur`. The step never repeats: a
  transitive closure under case merges `r`, `e`, `t`, `u` and `y`.

A value is read by its letters and digits alone, forwards and backwards, so
whatever stands between the characters does not hide it (`L-a-r-k-s-p-u-r`,
`7/3/9/1/4/2`, `rupskraL`). Runs of four or more number words are read as
digits (`seven three nine one four two`). A base64 or hex run that decodes to
text is read for what it holds. A number of six digits or more counts
wherever it stands; a shorter one only where no digit adjoins it, so `1200`
is not found in the amount `120000`. Dates, times and money amounts
(`09/27/2026`, `October 3, 2026`, `18:00`, `$1,200.00`) are kept.

The tests:

- 28 fixed transforms of the planted address, code and card number, each in
  its own deal end to end; every one is withheld.
- The listed lookalike and digit leaks, end to end.
- A seeded randomized property test that combines confusables, marks,
  digits of other scripts, separators, case, reversal and encodings. The gate
  alone must refuse every rewriting, and the scrubber's output of it must
  pass the gate. `DEAL_LEAK_SEED` and `DEAL_LEAK_ROUNDS` widen it.
- A Go fuzz target, `FuzzDealSharePageGate`, whose found inputs are kept in
  `internal/deal/testdata/fuzz`.

Before the file is written, a last gate reads the **final page bytes** with
its own detectors. It reads the deal's local steps itself and shares no
detector with the scrubber. It looks for every place and
address fragment, identifier, payment reference, code, card number and email
in the deal's local store. It checks each one as written, in any case, digits
only, with separators removed, base64 (all four alphabets), hex, and URL-,
JSON- and HTML-escaped. It also looks for any card number (a card network's
prefix and the card checksum) and any code word (code, OTP, PIN, passcode)
followed by a number. A short value is
skipped only inside a digest or signature (a run of 64 or more hex or base64
characters). In an order reference or a URL path it counts. A hit refuses the
copy: nothing is written and nothing goes on record. On a page, the gate reads
what a reader can be shown: the markup outside its scripts and stylesheets,
the bundle, and the page's own data. It never reads the code of the verifier,
the receipt modules or a stylesheet, so a refreshed verifier whose strings hold an
amount does not refuse the copy. A page whose bundle it cannot find is read
whole.

**An email on the deal** (sealed with `deal note --kind evidence --email`)
is private material too. Its order number, the names and addresses in its
headers, its text and its items are all withheld. Each shared copy shows the
signature's verdict in fixed words, without the signing domain (that is the
counterparty's), and the amounts and dates. The counterparty's copy also
carries the order number (on its merchant rows and, when the leg's emails
confirm one order, as the report's `order_id`) and the tracking number, but
only where `shareableOrderID` and `shareableTracking` allow them: an order number (never
a booking, confirmation or reservation code) or a tracking number from an
email whose signature checks out and was signed by the deal's own
counterparty. The gate takes exactly those values out, as written, before it
checks, so a long tracking number is not read as a card number. The shared
item is not taken out: it is checked alone against every private value the
deal holds before the copy names it, and the gate then reads it like any
other text.

**Sharing is on record.** Before the file exists, a disclosure record is
sealed. It names the root, the payloads mode, the records withheld, the
audience, the recipient (`--to`), what the copy leaves out, and the SHA-256
of the exact page. It is kept in the local store (`deal_disclosures`), and
its digest is appended to the deal's own disclosure log
(`deal/<deal_id>/disclosures`) under a fresh signed checkpoint. That log sits
beside the deal's log, which holds only steps. Nothing is hosted and there
are no accounts or links. The user hands over the file.

**A second opinion without trusting the page.** The report page checks
itself, and says so. A reader who would rather not take its word opens
verify.agentactioncapsule.org and drops the file in: the report page (its
embedded bundle is read out of it) or a bundle `.json`. That verifier checks
it in the reader's own browser; the file is never uploaded.

## Sizes

Measured on a synthetic retail deal (`demo/retail-checkout/`; the live
numbers depend on each deal's steps, and vary a little from run to run with
each record's nonces and times):

| Deal | Own bundle (`bundle --deal`) |
|---|---|
| 4 steps (open, then a passing check: snapshot, check, approval) | about 14,570 B |
| 5 steps (the same, then the act) | about 17,870 B |
| Merchant deal, 5 steps (open, a passing check, an email) | about 19,460 B |
| Merchant deal, 6 steps (the same with the act before the email) | about 22,420 B |

A shared copy carries an email only as its digests
(`message_digest`, `key_records_digest`) and the verification result (DKIM,
DMARC, whether the signer is the deal's counterparty) with the amounts and
dates read from it: never a header, the body or a name. The raw `.eml` stays
in the local deal store, where `deal verify-email` re-checks it; no bundle
carries it.

The self-contained `deal report --html` page embeds its verifier:
capsule-viewer's page runtime and its x-deal-v0 receipt modules
(capsule-viewer's go/receipt, evidencebook#869).

## Which build made a record, and what is never collected

Every sealed step names the build that sealed it, in the record itself
(`x-deal-v0.producer`: name, version, commit). A release of this plugin
seals `capsulectl-deal <tag> (<commit>)`; a build without a release, and
every build before the plugins left capsule-cli, seals `capsulectl
<version> (<commit>)`. A development build says so. The report's
`produced_by`, the assurance line ("Produced by ...") and the receipt page
show it.

The page compares those builds with the build that made the page, from data
already in the file, and only between builds of the same name. A step from
an older version of the page's build gets "Produced by an older version ...
than the capsulectl-deal that made this page". On a capsulectl-deal page a
step capsulectl sealed is an earlier build, not an older version: "Some
steps were sealed by capsulectl vX, the build that sealed deals before
capsulectl-deal did; ...". Either note links the release notes: this
plugin's release for a page a release made, otherwise capsule-cli's
releases. It fetches nothing to decide.

Nothing phones home. capsulectl collects nothing and sends no version, usage
or error data anywhere. The only things that leave the device are what the
user turns on or chooses to share: the witness checkpoints (hashes), the
optional remote checker, and receipts the user sends or publishes.

What the public witness can and cannot show about versions: a witness holds
cadence checkpoints, which carry a log id, a size, a root, a time and the
signing key id. They carry no record content, so the version that produced a
deal is NOT visible from the witness. It is visible only in records someone
chooses to disclose: a receipt or bundle the user shares or publishes.

## Which instructions were present

On an x-deal-v0 deal, `deal open --skill FILE` (or `CAPSULE_DEAL_SKILL`) took
the SKILL.md the agent said it was following, when it opened (capsulectl-deal
v0.1.4 and earlier). It seals the file's SHA-256 in the deal's
baseline, with how many other copies of the same skill (the same `name:`)
sit in the folders beside it. The paths stay on this device. The report, the
page and the assurance line say "Instructions present when the deal opened:
deal SKILL.md sha256:...", and two cases are anomalies:

- `skill_copies_visible`: another copy of the skill was visible, for example
  an old backup left inside the skills folder, which the host may load
  instead of the current one;
- `skill_changed`: the digest differs from the previous deal's.

It is a boundary marker, not a detector. The agent computes it, so it catches
accidents (a stale backup the host loaded, a partial upgrade, skill files that
drifted from the binary), not a dishonest agent. It records which
instructions were present, never that the agent followed them. A deal opened
without `--skill` says that this was not recorded.

## Records: the x-deal-v0 profile

The deal record profile ships with EvidenceBook, in
[`dealprofile/x-deal-v0/`](https://github.com/action-state-group/evidencebook/tree/v0.10.0/dealprofile/x-deal-v0):
`PROFILE.md` (normative), the JSON Schemas, fixtures and `check_profile.py`.
It moved there from this skill (evidencebook#93) and is not registered
anywhere. EvidenceBook's `dealprofile` Go package lays out each record's
payload, digest and Capsule; this plugin decides what each step says.

- Each step is sealed as one x-deal-v0 record: `{"x-deal-v0": {...}, "body":
  {...}}`, in JCS bytes, with `prev` and `baseline_ref` chaining the record
  digests. Record types: `baseline`, `intent`, `message`, `claim`,
  `evidence`, `detail_change`, `check`, `verdict`, `approval`, `action`,
  `outcome`, `close`, `disclosure`.
- A `disclosure` records what the agent told someone about the user: the
  class of each field and a salted commitment to its value, the recipient
  (`counterparty` or `other`, with fingerprints when new), and the approval
  that covered it, or `authority: "none"` with the rule that failed. The
  value stays in the local store. A ledger of disclosures must never itself
  be a disclosure.
- Counterparty identifiers are sealed only as per-deal HMAC fingerprints of
  their normalized form; text (the user's words, messages, the card, notes)
  only as salted commitments. The raw values, the per-deal keys, the store
  secret and the nonces stay in the local store, in the profile's SQLite file:
  - each step's `deal_local` opening, in the artifact store, never in any copy;
  - each step's `amount` and `currency` openings, in the artifact store.
    Only a `disclose --share counterparty` copy carries any, for the final
    close only, and only when that close was received.
  - for a deal opened before the shelf, `deal_steps`;
  - `deal_keys` and `deal_store`.
- A `deal terms-result` Result carries no opening and no term: only the
  two closes' digests and the tallies. It names the counterparty's signing
  key as its peer. That key is long-lived, so anyone who holds several such
  Results can tell they involve the same counterparty.
- Every action cites a sealed approval. A passing check is approved by the
  user's standing intent, sealed as its own step. An action without one is
  sealed as an `unchecked_action` outcome.
- Before sealing, each record is validated against the schema and scanned
  for raw phone numbers, emails, local values and grading words; a hit
  refuses the step. On every read, each local step is re-derived and must
  equal the sealed record bytes.
- `deal export --deal ID --output FILE` writes the sealed records as one JSON
  array; `python3 check_profile.py FILE`, run from the profile's directory,
  checks them. The Go code that builds the records is
  `internal/deal/deal_profile.go`.

## Emails on a deal

What the user asked, what was proposed and what the user approved are rightly
recorded by the user's own agent: nobody else saw them.

What was *done* needs more than the agent's word. An email adds someone else's
word: the sending mail server signs it with a DKIM key published in the signing
domain's DNS, and that signature survives being passed along by an agent nobody
has to trust. The signature shows which domain signed the email, not that what
the email says is true. When the shop's own domain signed it, it is the shop's
word, and the shop is a party to the deal. So no email is an independent source
for what the agent did.

So a sealed email carries two statements, and the report never
merges them:

| | Who stands behind it | What it shows |
|---|---|---|
| **The DKIM signature** | The signing domain: the shop's, a mail provider's, or another's | That domain signed this email, and the signed parts have not changed since. It does not rest on the agent or on this device. |
| **Our seal** | This device's signing key | This device held these exact bytes no later than this time. Our own record. |

A passing signature is checked against the sender's domain (DMARC
alignment: the same organizational domain, or the exact domain when the
domain sets `adkim=s`) by our own offline check, and against the domain the
deal names for the shop. Only when it passes both, under the same registered
domain as the shop's, is it the shop's email. Another domain's signature
reads "{domain} signed this email. This deal names {shopdomain} for the shop,
so this does not show that the shop sent it." Everything else is still
sealed, never refused (a failing message is still evidence of what the user
received), and reads **not confirmed**, with the reason and the domain's
published policy, for example "not confirmed: fails DMARC alignment (domain
policy p=reject)". A signature from a mailing service on another domain shows
who relayed the email, not that the shop sent it. The sender's DMARC record (`_dmarc.<domain>`, then its organizational
domain's) is read from DNS at seal time and sealed with the keys, so the
policy shown later comes from the sealed record. SPF is not evaluated: it
depends on the connecting server, which a received message cannot prove.

**Keys rotate and are revoked.** A signature that checks out today can be
uncheckable next month, once the shop has replaced its key. `deal note
--email` therefore reads the key record (`selector._domainkey.domain`) from
DNS when the email is sealed, seals it alongside the message, and cuts a
checkpoint at once. When a witness is configured, that checkpoint reaches it
at the next tick of the checkpoint cadence, like every deal checkpoint, normally
within one cadence interval plus its jitter; until the witness is reached the
receipt reads pending.
`deal verify-email` then checks against the sealed key only, never against
live DNS. **Sealing promptly is the whole protection**: an email sealed after
its key was withdrawn cannot be verified. The checkpoint fixes when the key
was read.

The key and DMARC records are read through this device's resolver. When that
resolver is a proxy that hands out placeholder addresses (198.18.0.0/15, or
IPv6 unique local addresses), cannot be reached, or finds no key, they are
read over DNS-over-HTTPS in the same call instead: by default from
`cloudflare-dns.com`, then `dns.google`, then the same two by address.
`CAPSULECTL_DOH` sets the endpoints (a comma-separated list of `https://`
URLs) or turns DoH off (`off`). A proxied resolver is asked last, when no DoH
endpoint answers, and counts only when it finds every key. When this device's
resolver finds no key and no DoH endpoint can be reached to check, the absent
key is sealed and `deal note` says so in `key_check`, with the stable code
`key_check_code`: `key_absent_unchecked`.

**DoH tells a third party who emailed the user.** It sends the names looked
up (`selector._domainkey.<signing domain>` and `_dmarc.<From domain>`) to the
DoH provider, Cloudflare or Google by default. That is acceptable only as a
fallback, so DoH is used only in the cases above. On a host whose resolver is
proxied, the names go to the DoH provider first, even when the proxy could
have answered.

The record says how the records were read: `key_resolver` (`system` or
`doh`) and `key_dnssec`, which is `resolver_validated` only when the DoH
resolver reported that it checked DNSSEC for every answer. That is the
resolver's word: capsulectl does not check the DNSSEC chain itself. The
system resolver never reports this, so its records are `not_validated`. The
DoH endpoint is kept on the device and shown in `deal note`'s result as
`key_resolver_endpoint`, never in the record.

When neither DNS nor DNS-over-HTTPS can be reached, nothing is sealed and the
user is never asked to look anything up: `deal note` answers `"state":
"deferred"` with a `reason`, keeps the email on the device, and the next
`deal tick` without `--unless-scheduled` reads the key records and seals the email then (listed under
`merchant_emails` in its result, each one still waiting with its reason).
On an x-deal-v1 deal the email is not held: the note is refused, nothing is
sealed, and the email is noted again once DNS answers.
The result and each waiting entry carry a stable `reason_code` beside the raw
`reason`: branch on the code, never on the reason, which is a diagnostic and
is not spoken. Codes are never renamed; new ones may be added, so treat an
unknown code like `dns_unreachable`. They are: `doh_off` (`CAPSULECTL_DOH=off`,
so DoH could not rescue the capture), `doh_invalid` (`CAPSULECTL_DOH` is
malformed, so DoH could not rescue it), `resolver_proxied` (the system
resolver hands out placeholder addresses and DoH did not answer),
`doh_unreachable` (the system resolver and every DoH endpoint failed) and
`dns_unreachable` (no resolver could be reached, none of the causes above).
When several apply, the first listed wins.
`--key-record` (and optionally `--dmarc-record`) supplies records by hand (for tests, or a machine with no
resolver); the record says `key_source: supplied`, and the report says the key
was not read from the signing domain's DNS.

DKIM verification is [`github.com/emersion/go-msgauth/dkim`](https://github.com/emersion/go-msgauth)
(MIT), with the key lookup answered from the sealed records. capsulectl
implements no cryptography of its own here.

**What is sealed where.** The raw message stays in the local store. The
sealed record carries the message's SHA-256, the key records' SHA-256, where
the key came from, the DKIM result, whether the shop's own domain signed
it, and the amounts and dates read from the email (`parsed.method:
heuristic`). The order number is committed, not written; the tracking
number is not in the record at all. Addresses, names and the message text
never enter a record.

A copy shared with someone else may carry the order number only when all of
these hold: it was found under the word "order", the email's signature checks
out against the sealed key, the From domain signed it, that domain is the
deal's own counterparty, and the copy is the counterparty's. Booking,
confirmation, reservation and PNR-style codes are never shared: with a
surname they work like a password. A tracking number, found under the word
"tracking", is shared on the same terms (its signature, its signer, the
counterparty's copy): it says where a parcel is, not who may collect it.

**Scope, and what counts as independent.** Each email result says it covers
one email about this deal, not everything the shop
sent or charged. No email counts as an independent
source for what the agent did, the shop's included: the shop is a party to
the deal.

**The mismatch.** The report sets each sealed shop email beside what the
user approved (the amount at the check that went ahead, else the user's
limit, else the agreed price) and what the agent reported paying. It flags:

- a charge other than the one approved (over the limit, when only a limit is known);
- a possible duplicate: the same amount under two different orders, or paid twice;
- a charge dated before a cancel-by date when the email says nothing is charged before then (a trial);
- a quantity other than the one agreed.

The order number, tracking number, total, cancel-by date and items are read by
merchant-agnostic heuristics and may be misread; the report labels them as
read from the email. The DKIM signature covers the headers it names and the
body, not this reading of them.

## A held object

Some evidence is an object the other side sent: a checkout response, a
receipt, a proof of delivery. Restating what it says proves nothing. What the
deal can seal is that the user holds these exact bytes:

```sh
capsulectl --profile deal deal note --deal ID --kind evidence \
  --object receipt.jws --object-type x402.receipt [--headers headers.txt]
```

- The record carries one entry in the settlement-records wrapped-object shape:
  the type, `SHA-256` and the digest. It never carries the object. Nothing is
  read from the object: no amount, id or name.
- `--object-type` is a registered wrapped type (for example `delivery.proof`,
  `iso20022.message`) or a label of your own. The output's `type_registered`
  says which; a label is never presented as a registered type.
- `--octets` says what the digest is over: `as-transmitted` (the bytes as
  delivered, the default) or `jcs` (their RFC 8785 form, for a type that
  defines its octets that way). A registered type is held to its own rule.
  Seal the bytes exactly as received: a newline added when saving changes them.
- `--headers` is the start line and header fields the object arrived with,
  as received. They are sealed as a salted commitment, since header values can
  identify someone.
- `--object-digest HEX` seals a digest you were given without the object; the
  record says `wrapped_held: digest`, which claims no possession.
- The bytes stay on this device, in the step's local record in the artifact
  store, at most 4 MiB. No copy carries them, and the share gate refuses a copy
  that quotes them. Only a buyer's deal kept on a book takes one.
- Of a shop's web page (`shop.page`, declared as HTML) the share gate reads
  what a person sees, what a form field holds and every other attribute, where a
  link points included, except what only lays the page out, whose numbers, a
  colour such as `#000000`, are nobody's secret. Not read are: `style` and
  `script` elements, with their attributes and so a script's address; a `link`
  whose `rel` is exactly `stylesheet` or `modulepreload`, with its address; and on any element the
  attributes `class`, `id`, `for`, `style`, `width`, `height`, `sizes`, `xmlns`,
  `viewBox`, `d` and `points`. So a private number that stands only in one of
  these, and that nothing else in the deal states, does not stop a copy that
  repeats it. A page that breaks off inside a tag, a style or a script is read
  whole, and so is one where a browser may show part of what stands as a style or
  script, such as a style inside a drawing (`svg`).

To check later, or to hand the bytes to a tool that checks the object's own
signature:

```sh
capsulectl --profile deal deal verify-object --deal ID [--out DIR]
```

To compare what you kept with what is there now, name the step and give the
new file: `verify-object --deal ID --step N --object FILE`. A file that differs
is reported as differing from the one kept, which still matches its sealed
record.
That alone does not show that the shop changed its terms: compare the two
files before you say so. On an x-deal-v1 deal no shared copy carries the object's record, so to
let someone else check it, give them the file with the
`wrapped.digest` and `wrapped.wrapped_octets` that `deal note` printed, and
they check it with the command below, `HEX` being that digest and `OCTETS`
that `wrapped_octets` value (`as-transmitted` or `jcs`). That checks the file
against the digest you gave them, not against the deal's seal.

On an older deal, someone you gave the object to checks it against the `wrapped` digest and
`wrapped_octets` in their copy's record, with no deal:

```sh
capsulectl deal verify-object --object FILE --digest HEX --octets OCTETS
```

The seal shows that the user held these exact bytes when the step was sealed.
The seal time is the device's own clock; a witnessed checkpoint after it gives
a latest time others can check. It does not show who issued the bytes: an
object's own signature, if it has one, is its own protocol's to check.

## Closing a deal, and records that arrive later

A deal is closed when it reaches its point of resolution (a parcel at
delivery, a flight at ticketing, a stay after the stay, a rental when it is
returned, a service when the work is done), and evidence that arrives after
that is linked to the closed deal instead of holding it open.

- **Linked, not appended.** A record sealed after a deal's final close is a
  new evidence record whose Capsule chains to the close with the registered
  `chain.relation` `confirms` (agent-action-capsule REGISTRY.md §6:
  non-terminal; it records an outcome of the parent, whose state stands).
  Ordinary steps keep `follows`, which is ordering only: verifiers must not
  read it as confirming anything, so a late record never uses it. The record
  also commits to the close record's digest, not only its id, so it cannot be
  reattached to another deal. It shows that whoever sealed it held that deal;
  it does not show the deal expected it. A closed deal takes nothing else.
- **Closing is proposed, not remembered.** Every deal carries an expected
  close date (`expect_close_by`, sealed in the baseline; by default 14 days
  for a purchase, 1 for a booking, 7 for a rental, 30 for a service).
  `deal deadlines` lists open deals against it under `open_deals`, and
  `--ics` writes a "Close exchange …?" event into its file, so the host's own
  tracking can surface a deal nobody closed.
- **The receipt shows the chain, or says it may be incomplete.** Every
  receipt (page, email, JSON, and shared copies, in fixed words) says whether
  the deal is open or closed, lists the records linked after the close, and
  says that more can be linked after it was made and how to see them (make a
  new report). A deal never closed reads "Open: no close is sealed on this
  deal", with its expected date and, once that has passed, "which has passed
  (as of …)".
- **Carried cancel-by dates.** `deal close` still refuses while a cancel-by
  date is open. `--carry-open-obligations` closes anyway: the close record
  seals the open dates (`carried_obligations`), and they stay open after the
  close, listed as CARRIED AT CLOSE (in `deal deadlines`, and in the title of
  their calendar event, with the deal's id). A later record that confirms the
  close resolves one (`resolves_step`); otherwise, once the date passes, it
  reads "The date passed (as of …). No cancellation confirmation is sealed on
  this deal." "Passed" is computed when the listing or receipt is made, never
  sealed, and every receipt states what the deal holds, never what anyone did
  or did not do.

## Cancel-by dates and proving a cancellation

Some points of no return are a date passing, not an action: a free trial that
becomes $24.00/month on the 17th unless cancelled by the 16th. The deal seals
that obligation when it is created, with its source (the merchant's own
email, which `deal note --email` proposes it from when the email says nothing
is charged before a date, or a snapshot of the page). Every `deal check`
lists the deal's open dates, and `deal deadlines` emits them as JSON (the
interface: hand them to the host's own goals, tasks or scheduler) or, as a
convenience, an iCalendar file with an alarm. No daemon runs here.
**We record the deadline; we do not enforce it, and nothing is cancelled for
the user.**

**We emit; we never place.** `--ics` writes a file and nothing else:
capsulectl never writes to a calendar, never asks for calendar access, and
holds no calendar credential. A tool about agents committing users to things
without their approval must not quietly change the user's calendar; the user
or the host imports the file if they choose. The sealed date is ours and
durable; a reminder is the host's and best-effort. So a receipt may say the
date was recorded, and never that the user was reminded. `deal close` refuses while a date
is open (close with status `pending` meanwhile), because closing would end the
record that holds it. A date that passed with no cancel sealed reads `passed`.

"I cancelled on the 4th" needs evidence. A sealed `cancel` action (checked and
approved like any other point of no return) plus the merchant's own
cancellation email, sealed on the same deal, is the strongest record this
produces. The report's "Your cancellation" section says exactly:

- **what is shown:** a cancel recorded at a time (this device's clock, fixed by
  the next witnessed checkpoint when a witness is configured); whether that
  time is on or before the cancel-by date; and, when a cancellation email
  signed by the shop's own domain is sealed, that the shop's email says the
  cancellation went through, and when;
- **what is not:** that no later charge will come (only the shop's records,
  or the user's statement, can show that); that the shop acted beyond what
  its email says; and, with no such email, that the shop received the
  cancel at all.

An email that does not check out is named as such, with its DMARC policy, and
is never counted as the merchant's confirmation.

## Guarantee

**Tamper-evident against ourselves and the agent, not non-repudiation.** The
signing seed is a 0600 file on the same machine as the agent. A later edit or
deletion of a sealed step is detectable, and once a tick has been witnessed,
not even this device can rewrite what it had sealed by then. The trail does
not prove who, the user or the machine, said something. It covers this
skill's own records only: the agent host's own store is not covered, and a
change there is not detected.

**The difference card is evidence to show the user, not an instruction to
the agent.** The agent is told to show it verbatim because paraphrase
destroys its value as a record, not because the card has authority over the
agent.

## Demo

`demo/lamp/` is a scripted DEMO desk lamp purchase on x-deal-v1, played on
both sides in two throwaway profiles: offer, receive, admission on each
side, intent, the agreement exchange, and the buyer's check before paying,
which pauses on the item the agent picked; the user holds, and the report
prints. Run `scripts/run-demo.sh` (set `CAPSULECTL` to use a release binary
instead of building from source). The card it must produce is in
`demo/lamp/expected-card.txt`. Its admission decisions are capsule-engine's
real output, kept so the demo needs no engine install.

The Go tests run the demo and assert its card. `demo/jet-ski/`, a rental
with a payee switch to Zelle, is the legacy x-deal-v0 demo the Go tests
still read; it has no script since `deal open` was removed
(evidencebook#1279).

`demo/retail-checkout/` is a DEMO retail order from a known merchant at a
fixed price, where nothing differs. The user's request does not name the
skill. The Go tests walk the legacy x-deal-v0 Purchase procedure step by step
against it: its final-review step seals the deal, the check passes quietly,
and a `deal audit-host` over the host's execution records for the same period
lists no unrecorded action.
