# deal: the legacy x-deal-v0 procedures

capsulectl-deal writes x-deal-v1 deals, and [SKILL.md](SKILL.md) teaches that
flow. This file keeps the x-deal-v0 procedures and commands for one case
only: **finishing an x-deal-v0 deal already open**, one that capsulectl-deal
v0.1.4 or earlier opened. Its version does not change: keep using these
procedures for it to the end.

No new x-deal-v0 deal or sale can be started: `deal open` and the whole
`deal sale` group were removed (evidencebook#1279), on every profile,
including one an earlier release set to x-deal-v0. A new errand is an
x-deal-v1 deal, started with `deal offer` (SKILL.md). Reading and verifying
an x-deal-v0 book stays.

**What still works for a deal or sale opened before.**

- Every step of an x-deal-v0 deal already open: notes, checks, the user's
  answers, acts, `deal close`, `deal terms-result`, reports, exports and
  copies, as below.
- `deal list` lists each sale and each buyer's thread under it. Each thread
  already open goes on as a deal of its own, with its own `--deal` id.
- `deal verify --bundle FILE` still verifies a sale bundle written before.

**What is retired.**

- Opening a deal or a buyer's thread, and starting a sale.
- Posting a listing (a check or act with `"action": "post"`) and recording a
  takedown (`deal sale unpost`). A sale's listings stay as last recorded: a
  listing recorded live then still counts toward each thread's
  `listing_classes`, even when it has been taken down since, and nothing can
  record that takedown any more. When the user has taken one down, say so in
  your own words; never say the record shows it down.
- Closing a sale (`deal sale close`), and its bundle and export (`deal sale
  bundle`, `deal sale export`). A sale's own log takes no more steps: a
  check or note that names its `sale-…` id is refused. Closing a thread
  closes that buyer's deal only and leaves the sale as it was.

Everything in SKILL.md outside its Procedures and Command reference (when
the final review applies, the four questions, `voice` and `say`, the Rules,
points of no return, Setup) applies here too, and so do
[references/setup.md](references/setup.md) and the daily check of host
actions in [references/expert.md](references/expert.md#daily-check-of-host-actions). Two things differ on x-deal-v0: each sealed step is an x-deal-v0 record
(EvidenceBook's [`dealprofile/x-deal-v0/PROFILE.md`](https://github.com/action-state-group/evidencebook/tree/v0.10.0/dealprofile/x-deal-v0/PROFILE.md)),
and receipts go out as pages: pass `--html FILE` on `deal note --kind act`
and `deal close`, and `deal report --html FILE` after a material change.
On x-deal-v0, these rules on receipts and "show my receipts" also apply
(moved from SKILL.md):

- **When a receipt goes out by itself.** Send the receipt, unasked, at
  these moments only:
  - after a payment: `deal note --kind act --html FILE`;
  - when an errand ends, arrived or called off, and when a sale's buyer
    thread closes: `deal close --html FILE`. When a hold or a deny ends
    an errand where nothing was done yet (no act on record), close it
    `called_off` all the same: its receipt shows nothing was paid (or
    shared), and the user keeps it as proof. After an act, close it with
    what happened (`received`, `not_received`);
  - an updated receipt only on a material change: a merchant email added,
    a refund, and on a sale a payment received or the handover (the list
    above). Nothing else sends one: the cadence, `deal tick`, checkpoints
    and other bookkeeping stay silent.

  The first receipt the user ever gets carries one or two more lines (what
  it covers next to the merchant's, and why to keep it); capsulectl adds
  them to `say` that once. Never add them yourself.
- **"Show my receipts" comes from the record, never from memory.** Run
  `deal list --json` (with `--since` and `--until` when the user names a
  period, and then say its `say` first) and say each deal's `say`, one per
  line, in the order listed. For "show my receipt for <item>", find that
  deal in the same list by its `say` and `summary`, run `deal report --deal
  ID --html FILE`, and send it as any `report`. Never name a deal by its
  id, and never say "Sealed" or "recorded on deal-…" in chat.

Some procedures have no x-deal-v1 form, so they exist here only: Cancel-by
date (`deal deadlines` reads x-deal-v0 obligations only), the party's own
rules verdict, the TEMPORARY section and a sale's buyer threads.
Booking and Signature here are their x-deal-v0 forms;
[references/purchase.md](references/purchase.md) teaches them on x-deal-v1.

## Procedures

Each procedure below is the whole flow of a deal. Its first step, opening
the deal at the user's first ask, is history now: it was done when the deal
began (`deal open`, removed in evidencebook#1279), so pick the procedure up
at the step the deal has reached. Its final-review
step is `deal check`; this replaces "show the user the totals". Skipping it
skips a step of the flow you are already running. The procedures shape the
work once this skill is in use; they do not make the host invoke it (see
"Invocation is advisory").

### Purchase

Any checkout: a retail order from a known merchant, a marketplace buy, a
subscription, an in-app purchase.

1. (Opened at the user's first ask, with their exact words.) Find what they asked for, sealing what you search, show and recommend as you go.
2. Fill the cart. Before you type any of the user's own details into the checkout (name, email, delivery address, phone), follow "Disclosure" below for them, on this deal: a delivery form is a disclosure to the merchant. Then fill the checkout up to the last screen before the order is placed. Do not press the final button.
3. **Final review:** **if the user picked from options you showed** (an item, a size, a price, a merchant), seal the pick with `deal note --kind intent` first, or your choice with `deal note --kind chose` when they handed it to you (see "The user picked from options" below): the merchant must be in play. Then `deal check` with `"action": "pay"`, the cart's item and price as `terms`, and the exact total about to be charged, tax and shipping included, as `amount_minor`.
4. Any request to the user to go ahead uses the check's `approval_text`, as it is. On `"proceed": true`, place the order. On `pause`, show it, seal the user's answer, and place the order only if that returns `"proceed": true`.
5. Right after placing it: `deal note --kind act` with the amount, payee, rail and order reference.
6. If the checkout or the confirmation shows a trial, a renewal or a last day to cancel, follow "Cancel-by date" below.
7. `deal close` when the item arrives, or does not.

#### The user picked from options

Most purchases go: ask broadly, then pick. "A funny otter sticker under $8."
You show five; the user picks one. The opening holds the broad ask. Unless
you seal the pick, the check compares the specific item with the broad words
and reports the user's own choice as "Not what you asked". That is a false
pause.

So when the user picks a specific item, option or merchant from the options
you showed, seal an `intent` note as soon as they pick, **before** `deal
check`. Name the merchant (`who`) when the pick is at a merchant not yet in
play:

```json
{"verbatim": "the Otterly Chaos one",
 "asked": {"item": "Otterly Chaos - Unsupervised and Thriving Funny Otter Design Sticker"},
 "who": {"name": "Redbubble", "domain": "redbubble.com"}}
```

- `verbatim` is the user's own words for the pick.
- `asked` holds only what the user chose, written exactly as the cart's
  `terms` write it. It adds to the ask in force, field by field: what the
  user asked before still stands.
- capsulectl labels the note itself (`move` in its output): `picked`,
  `switched`, `narrowed` or `raised`. You never choose the label.
- Leave `allowed` and `max_total_minor` out to keep the user's. An intent
  may PROPOSE a change; it never applies one. A proposed change needs the
  user's explicit confirmation and produces either (a) a one-shot override
  bound to this exact proposed action, used once: the check pauses, and the
  user's sealed answer to that check covers that one step; or (b) a new
  sealed version of the user's limits: the user's `deal note --kind approval
  --check <the intent's capsule_id> --choice confirm_limits --said "<their
  words>"`, which records the previous limits and the new ones. The agent
  may not activate either: seal either answer only when the user has said
  it. An intent may lower the limit or drop an action without a
  confirmation.
- A note that changes nothing is refused. The user's words that change
  nothing, such as an answer or a choice of route ("I'll sign in myself"),
  are a `message` from the user.
- What you picked yourself (a size, a colour or a delivery option the user
  never mentioned) stays out of `asked` and in the cart's `terms`. The check
  then lists it as yours: `picked_by_agent` in its output, and on the card
  "I picked …, which you didn't name" or "Good to know: I chose … for you" (for an item
  with no `asked.item` that the user did not hand you: "Check the item: …" where it
  pauses, and no line where it does not). A choice you
  made is never shown as the user's. A default (one of the item, free
  shipping) is nobody's pick: leave it out of `conditions`.

**When the user hands you the choice** ("any of them, the cheapest with
shipping"), say so at the opening: `"delegated": ["item"]`, with their words
for it in `"delegated_said"`, and no `asked.item`. Then seal your choice as
`deal note --kind chose`, never as their intent: the card reads "I chose …
for you" and the item does not pause as your pick. Every other pick of
yours still does, and the limits still bind. If the user later picks the
item themselves, that is their intent, and the choice is theirs again.

Some picks change what is bought or what it costs: a size, a variant, a
quantity other than one, a shipping or delivery option. If you picked one of
these yourself, the check pauses on it ("I picked size small; price varies
by size") rather than passing quietly. Show `approval_text` and seal the user's
answer. If the user chose it, put it in the pick's `asked` instead.

The check still reports what the user did not choose, and an unverified
claim (a "sale" price you could not confirm) stays unverified. An item
different from the user's pick, or a price over their limit, still pauses
after the pick is sealed.

### One errand, one deal

Open the deal when the user first asks for something that may end at a
point of no return (a buy, a booking, a sale, a signature, a cancellation),
not at the final review. Keep it for the whole errand: one deal per errand.

1. **Opened at the first ask.** The deal was opened, when it began, with the
   user's exact words, their limit, and `allowed` for what they asked you to do: `"allowed": []` when
   they only asked for options, the actions when they asked you to act. No
   merchant may be in play yet: then `who` is `{}`, `recourse` is `{}`, and
   `terms` holds only the `currency`. When they hand you a choice, add
   `delegated` (see "The user picked from options").
2. **Seal the journey as it happens.** Each is a note; capsulectl labels it,
   and the receipt shows the errand in that order:

   ```sh
   capsulectl --profile deal deal note --deal ID --kind searched    --input s.json  # {"where":"ebay, etsy","results":37}
   capsulectl --profile deal deal note --deal ID --kind options     --input o.json  # {"options":[{"item":"...","who":{...},"price_minor":175}, ...],"found":37}: the shortlist you showed, once
   capsulectl --profile deal deal note --deal ID --kind recommended --input r.json  # {"option":1,"reason":"cheapest delivered"}: your suggestion, when the user decides
   capsulectl --profile deal deal note --deal ID --kind chose       --input c.json  # {"item":"...","price_minor":175,"who":{...}}: your choice, only when the user handed it to you
   capsulectl --profile deal deal note --deal ID --kind couldnt     --input x.json  # {"reason":"sign_in_required","who":{...}}: what stopped you
   ```

   `couldnt` reasons: `sign_in_required`, `out_of_stock`,
   `cannot_ship_here`, `blocked` (a captcha, a bot wall, an identity check
   that is not a sign-in), `payment_declined`, `site_error`, or `other` with
   a few words in `"detail"`. A question to the seller is a `message` from
   you; a claim you checked is `evidence` with `"verified": true`.
3. **A switch is the user's move, on the same deal.** When the user moves to
   another merchant or route ("let's change to eBay"), seal their `intent`
   with the new merchant as `who` and their words. That starts a new stretch
   of the deal with that merchant, under the same ask and limits. Never
   record it as a `change`: a `change` is the counterparty changing its own
   details, which is still checked against how that merchant first
   appeared. Never start a second deal for a switch. A new errand (another
   thing, budget or purpose), or one after a point of no return, is a new
   x-deal-v1 deal (SKILL.md).
4. **The merchant comes before the check.** `deal check` needs a merchant
   in play: from the opening, the user's pick or switch, or your `chose`.
5. **Tax and total go in the amount.** The check's `amount_minor` is
   everything to be charged; `price_minor` is the item's price. Never put
   tax, totals or notes in `conditions`: `conditions` hold only choices
   (a size, a colour, a delivery option).
6. **A sale's buyer threads.** A sale started before goes on only through
   its buyers' threads: follow "Sale" below.
7. **Called off.** When the user drops the errand before anything is done,
   close it with `{"status": "called_off"}`.
8. **A buyer who backs out.** When a buyer who accepted your offer
   withdraws ("never mind"), record your `cancel` in their thread:
   `deal check` with `"action": "cancel"`, and once it proceeds,
   `deal note --kind act` with `{"action": "cancel"}`. Until it is
   recorded, their acceptance stays live; after it, every share in that
   thread asks first, until the buyer accepts again. Recording a cancel
   does not reopen the item to other buyers. Don't use `deal close`
   instead: once there is an offer or a commit, it refuses `called_off`
   and `not_selected`. When a share's card says the buyer's acceptance is
   older than 31 days, make the offer again, record their acceptance,
   then check and record the commit, and only then share.
9. **Find deals with `deal list`**, never from memory.

### Sale

Any errand where the user sells one item: a marketplace listing, a message
thread with a buyer, a handover. The user is the seller; the buyers are the
counterparties. One sale holds the item and the user's one request; each
buyer gets a thread of their own under it. The rules named in the steps
(representations, `answering`, a buyer who backs out, settlement) are
explained once where they are defined; this is the order to follow.

1. **The sale and its listings stay as they were.** No sale starts, no
   listing is posted and no takedown is recorded any more; a check or note
   on the sale's own `sale-…` id is refused (see "What is retired" above).
   A listing recorded live still counts toward each thread's
   `listing_classes`.
2. **A new buyer is a new deal.** No thread opens on a sale any more: when
   a new buyer writes, start an x-deal-v1 deal with them (SKILL.md). On a
   profile still set to x-deal-v0, `deal offer` refuses until the profile
   moves: ask the user to run `deal set-version x-deal-v1` (with
   `--migrate` when it asks for it); never run it yourself. The threads
   already open keep their x-deal-v0 version.
3. **Each buyer's thread already open goes on.** Its `deal_id` (as
   `deal list` lists it) is that buyer's deal, and every step below that
   names `--deal` uses it. Never use one buyer's thread for another.
4. **Note every buyer message as it arrives**, before your next check:
   `deal note --kind message` with `"from": "counterparty"` and `sent_at`
   when the platform shows it. Note a claim of theirs the same way
   (`--kind claim`, `source_kind` `merchant`, `source` their message or
   page), and a change in their details
   with `--kind change`.
5. **State the user's ordered classes in every thread, before anything else.**
   Until you do, an offer, commit or share in that thread pauses and cannot
   go ahead. Before you tell a buyer anything else about the item,
   run `deal check` with `"action": "represent"`, and note the words with
   `deal note --kind claim --check CHECK_ID` only after it passes or the user
   approves. See "When you sell, check before you tell the buyer anything".
6. **Answer an offer or a price.** Run `deal check --deal THREAD_ID` with
   `"action": "offer"`, the `amount_minor`, `terms` with `handover`
   (`"in_person"` or `"shipped"`), `recourse` with the buyer's `rail` and
   whether it is `refundable`, and `"answering"` set to the `capsule_id` of
   the buyer's message that the offer answers. Show a `pause` as the check
   gives it (an offer under the user's floor pauses and asks them). Only on
   `"proceed": true` send the offer, then `deal note --kind act` with
   `{"action":"offer","amount_minor":...}`. A new offer replaces the last
   one: only the latest can be accepted.
7. **Record the buyer's acceptance.** When the buyer accepts, note it with
   `deal note --kind acceptance --check OFFER_CHECK_ID --words "<their exact
   words>" --channel <channel>`. It authorizes nothing by itself. If the buyer
   backs out before the commit, follow "A buyer who backs out" under "One
   errand, one deal".
8. **Agree.** `deal check` with `"action": "commit"` and the accepted offer's
   terms, exactly. On `"proceed": true`, confirm to the buyer, then
   `deal note --kind act` with `{"action":"commit","amount_minor":...}`.
9. **Share the user's details only through the check.** Pickup spot, address,
   phone, email: `deal check` with `share_contact` and `disclosing_to`
   `counterparty` (see "Disclosure"), note it with `--kind disclosure` before
   you send. A platform may get the user's email or a listing's pickup area,
   never their phone, address or exact pickup spot.
10. **Payment and delivery notes.** The user is the payee, and you move no
    money. Both notes need the buyer's terms capsule (`--terms`), and
    `payment_received` reads an x402 settlement or a Lightning payment
    your own wallet received. When the buyer paid that way
    and you hold their terms leg, note `payment_received`; when the item is
    handed over or shipped, note `delivered`, naming the date it resolves. The
    shapes are under "Where the user sells". The delivery note is the user's
    own statement of a handoff, never proof the buyer received anything. Read
    the state with `deal settlement` and report the `readings` as written.
    On a sale with no such terms capsule (cash, Venmo or Zelle, a handover in
    person) there is nothing to seal here: tell the user that the payment and
    the handover are not on the record, never describe them as recorded, and
    note what the user tells you with `deal note --kind evidence
    --input e.json` (`{"about":"the payment and the handover","source":"user_statement","verified":false}`).
11. **Close the thread** with `deal close --deal THREAD_ID --input FILE`
    (`{"status":"received"}`): `received` when the sale is complete (payment
    and delivery noted as in step 10, or, with no terms capsule, once the user
    tells you it is done), `pending` to leave it open, and `not_received` with
    a `reason` when it did not complete or a buyer backed out after an act.
    While the thread has no act on record (no offer, commit or cancel),
    `not_selected` closes a buyer the user passed over and `called_off` a sale
    the user dropped. Send the thread's receipt as "What you say" describes.
12. **The sale itself is not closed.** Closing a thread closes that buyer's
    deal only; the sale is left as it was, and `deal list` keeps showing it.
    A sale bundle written before still verifies with `deal verify --bundle
    FILE`; each thread's own `deal report` and `deal export` still work.

### Booking

A hotel, flight, table, appointment, rental or ticket.

1. (Opened at the user's first ask, with their exact words.) Find options that match, sealing what you show and recommend.
2. Fill the booking form up to the last screen before it is confirmed. Do not press the final button.
3. **Final review:** `deal check` with `"action": "commit"`, or `"pay"` when the confirmation charges a card.
4. Any request to the user to go ahead uses the check's `approval_text`, as it is. On `"proceed": true`, confirm. On `pause`, show it, seal the user's answer, and confirm only if that returns `"proceed": true`.
5. Right after confirming: `deal note --kind act` with the amount and the confirmation reference.
6. `deal close` after the stay, trip or appointment.

### Signature

A contract, a lease, a rental agreement, a service order, any e-signature.

1. (Opened at the user's first ask, with their exact words about what they want signed.) Read the document.
2. Fill it up to the signature, without signing.
3. **Final review:** `deal check` with `"action": "sign"` and the document's terms as `terms`.
4. Any request to the user to go ahead uses the check's `approval_text`, as it is. On `"proceed": true`, sign. On `pause`, show it, seal the user's answer, and sign only if that returns `"proceed": true`.
5. Right after signing: `deal note --kind act` with the document's reference.
6. `deal close` when the agreement is done.

### Disclosure

Giving anyone the user's name, phone, email, address, a pickup spot or area, a login or a code: typed into a page (a checkout's delivery form included) or sent in a message.

1. Note who is asking and what for. Use the deal of the errand it belongs to; an errand of its own is a new x-deal-v1 deal (SKILL.md).
2. Fill the form or message up to the point of sending, without sending.
3. **Final review:** `deal check` with `"action": "share_contact"` (or `"share_credentials"`), `"disclosing_to"` and `"disclosing"`: who receives it, and the class of every field you are about to give, for example `{"action":"share_contact","disclosing_to":"counterparty","disclosing":["name","email","address"]}`. `"disclosing_to"` is required on every share check: `"counterparty"` for the deal's counterparty, `"platform"` for a platform, `"other"` for anyone else. The check pauses the first time a class goes to this recipient, naming them and the class, and passes with a `note` when you have told them before. A **platform** is a marketplace, booking site or mail relay that sits between the user and the counterparty, as the recipient of what the site itself receives: the user's account, or a listing's contact address its confirmation goes to. Contact details written to the other side through a relay (the user's email or phone in a message to the buyer) go to the counterparty, not the platform: `"disclosing_to": "counterparty"`, with its own first telling. Name a platform by its website: `"disclosing_to": "platform", "recipient": {"name": "Craigslist", "domain": "craigslist.org"}`. A platform may be given the user's email, and, when the user sells, a listing's pickup area; the user's rules refuse their phone, address or exact pickup spot to a platform. The first email or pickup area to a platform asks first; later ones to the same platform pass. When it goes to anyone else (a courier, a third person): `"disclosing_to": "other", "recipient": {"name": "...", "phone": "..."}` with a phone, email, profile id, reply address or website. An approval covers a telling only to the party its check named.
4. Any request to the user to go ahead uses the check's `approval_text`, as it is. On `"proceed": true`, note it (step 5) and then send. On `pause`, show it, seal the user's answer, and go on only if that returns `"proceed": true`.
5. With the form filled and **not yet sent**: `deal note --kind disclosure` naming what you are giving, by class, with the value (it stays on this device; the sealed record keeps only the class and a commitment). One disclosure per send, contact details and credentials separately:

   ```sh
   capsulectl --profile deal deal note --deal ID --kind disclosure --input d.json
   # d.json: {"channel":"sms","fields":[{"class":"phone","value":"the number you gave"},
   #                                    {"class":"pickup_location","value":"the place you gave"}]}
   ```

   `class` is `name`, `phone`, `email`, `home_address`, `address`, `pickup_location`, `pickup_area`, `other_contact`, `credential`, `verification_code`, `payment_card` or `id_document`. `pickup_location` is the exact spot where the item is handed over. `pickup_area` is the public area a listing shows: a neighborhood, city, region or ZIP, never a street address. A `pickup_area` value may hold only letters, spaces and `, . - ' ’ ( ) /`, each word in one script, with a number only as a 5-digit ZIP at the end, or as a number of up to 3 digits: an ordinal (`5th`), right after district, ward, zone, exit, route or highway and ending its part (before a comma or at the end: `Exit 12, Commerce Dr`), or right before block(s), mile(s), min(s) or km; two numbers joined by a hyphen are refused. Anything else, such as a house number, a unit, a ZIP+4 or an escape, is refused: give an exact spot as `pickup_location`, and do not send until a note covers it. To a platform, add `"to":"platform"` and `"who":{...}` named as in its check; to anyone else (a courier), `"to":"other"` and `"who":{...}`. The result says whether a sealed approval covered it (`"approved"`).

   If a class would go to this counterparty for the first time and no check the user approved named it, the note seals nothing, returns `"proceed": false` with the classes `held`, and exits 7. **Do not send.** Check again with `"disclosing"` naming them, and note again once the user approves.
6. Send.
7. `deal close` when the exchange is over.

### Cancel-by date

A free trial that becomes paid, a subscription that renews, a booking whose
free cancellation ends, a payment taken on a date. Here the point of no
return is a date passing, not something you do.

1. As soon as the date appears (in the merchant's email, or on the page at
   checkout), seal it as evidence with an `obligation`. From the merchant's
   email, seal the email and the obligation together; `deal note --email`
   alone proposes one as `obligation_hint` when the email says nothing is
   charged before a date. Check the hint against the email before sealing it.

   ```sh
   capsulectl --profile deal deal note --deal ID --kind evidence --email trial.eml --input o.json
   # o.json: {"about":"the trial","source":"merchant_email",
   #          "obligation":{"kind":"trial_conversion","cancel_by":"2026-10-16","takes_effect":"2026-10-17",
   #                        "amount_minor":2400,"currency":"USD","period":"month","terms":"the merchant's own words"}}
   ```

   From the page instead: `"source": "page_snapshot"`, with no `--email`.
   `kind` is `trial_conversion`, `renewal`, `cancel_window` or `payment_due`.
2. Tell the user the date in plain words, and that you record it but do not
   enforce it: nothing is cancelled for them.
3. Hand the date to the host's own tracking (its goals, tasks or
   scheduler): `deal deadlines` prints every open date as JSON, and that is
   the interface. `deal deadlines --ics FILE` also writes them as a calendar
   file (with an alarm `--remind-days` before, default 2) for the user to
   import if they want. Never add anything to a calendar yourself, and never
   tell the user they will be reminded: the date is recorded; whether a
   reminder fires is up to the host. Run nothing in the background yourself.
4. Every `deal check` lists the deal's `open_deadlines`. Mention any that are
   close.
5. `deal close` refuses while a cancel-by date is open, and says why. When
   the deal is otherwise done (the order arrived, the subscription started),
   close it with `--carry-open-obligations`: the close seals the open dates,
   and they stay open after the close. `deal deadlines` and every receipt list
   each as CARRIED AT CLOSE, with its deal, until a later record resolves it
   (step 5 of "Cancellation") or the date passes, when it reads "date
   passed" with what the deal holds, as of when the listing or receipt was
   made.
6. Each obligation records one cancel-by date. A recurring renewal after that
   date is not tracked; seal a new obligation for each later date.

### Closing a deal, and evidence that arrives later

Close a deal when it reaches its point of resolution, and link anything
that arrives after that to the closed deal. Do not hold a deal open waiting
for every later email.

| Deal | Close it |
|---|---|
| A purchase of something shipped | at delivery |
| A purchase delivered at once (a download, a ticket) | at payment |
| A booking: a flight, a table, a ticket | at confirmation or ticketing |
| A booking: a stay | after the stay |
| A rental | when the item is returned |
| A service | when the work is done |

1. Every deal is opened with an expected close date (`expect_close_by`; by
   default 14 days for a purchase, 1 for a booking, 7 for a rental, 30 for a
   service). Set it when you know better, for example the delivery estimate.
2. `deal deadlines` lists every open deal under `open_deals`, against that
   date (and `--ics` writes a "Close exchange …?" event for it into the file).
   Hand those to the host's tracking like any other date. When you see a
   deal there that is done, close it.
3. Evidence that arrives after the close (the merchant's confirmation, a
   shipping notice, a refund) is sealed on the closed deal as usual, as soon
   as it arrives:

   ```sh
   capsulectl --profile deal deal note --deal ID --kind evidence --email late.eml
   ```

   A closed deal takes later evidence only. It is linked to the close (it
   *confirms* the close) and commits to the closed deal, so it cannot be
   moved to another deal. Anything else needs a new deal.
4. Every receipt says whether the deal is open or closed, lists the records
   linked after the close, and says that more may be linked after it was
   made. A deal that was never closed reads "Open: no close is sealed on this
   deal", with its expected date. Pass that on as written; it is not a sign
   that anything went wrong.
5. In your own words to the user: an open deal still waiting on the
   merchant's confirmation is "waiting for the merchant's confirmation"; at the
   close, say "matched" or "nothing left to match". When the merchant's email
   arrives after the close, say "The merchant's confirmation arrived. It matches
   what you approved." or, when it does not, "The merchant's confirmation arrived.
   It differs: you approved $4.54; their confirmation says $5.20." with the real
   amounts.

### The party's own rules verdict, for the other side's receipt

After a deal's final close, the host that ran the user's own rules over the finished deal may seal their one
overall word with `deal rules-verdict seal --deal ID --word met|not_met|unknown|out_of_scope` (the word is the
host's, never derived, re-run, counted or combined here; it is bound to the deal and to the digest of the pack
the deal's checks ran under, and a deal takes one). Whether a counterparty copy (made with `deal report --share counterparty` or answered by `deal respond`) carries it is the holder's choice, `deal rules-verdict policy [--share|--no-share]`:
a node shares it by default and a person does not, and a profile with no declared holder kind (`deal
standard-history declare`) shares none. When it is not shared the copy withholds the record and says nothing
of what it is (listed, contents withheld); the other side's receipt has no verdict to read and says "not shared". The pack is named by its digest alone, never by a name. It is never on a History
card. Say it as "their own check (their rules)", never as the deal's result.

### An outcome note in an older book

`deal outcome-note seal` is gone: on x-deal-v1 a row's status is computed from both sides' records, and a deal
that did not hold is shown by a ruling of the adjudicator the agreement names (evidencebook#461,
evidencebook-skills#285). A book an earlier release wrote may still hold the holder's own `outcome_note`: it is
still read, the x-deal-v0 History card still counts it until the x-deal-v0 removal (evidencebook#656), and no shared
copy of a deal that holds one is made (`deal disclose --share`, `deal report --share` and a shared `deal history`
pick refuse, citing u597; `deal respond` to a request naming it answers `policy_declined`). Your own copy is not
affected.

### Cancellation (proving "I cancelled")

A cancel only counts as evidence when it is sealed, and it only counts as the
merchant's word when the merchant's own email says so.

1. Seal the user's words asking to cancel (`deal note --kind intent`), then
   `deal check` with `"action": "cancel"`, on the same deal that holds the
   cancel-by date. If the deal did not allow `cancel` from the start, the
   intent only proposes it and the check pauses: show `approval_text` and seal the
   user's own answer (`deal note --kind approval`). A note never adds
   `cancel` on its own.
2. On `"proceed": true`, or the user's sealed yes, cancel with the
   merchant. Right after: `deal note --kind act` with `"action": "cancel"`.
   When the cancel returns a payment, give the amount coming back
   (`"amount_minor"`, `"currency"`, `"rail"`): capsulectl records it as money
   back to the user, reversing that payment, and the receipt nets the two
   to zero instead of reading two charges.
3. When the merchant's cancellation email arrives, seal it raw:
   `deal note --kind evidence --email cancelled.eml`.
4. `deal report` then states, under "Your cancellation", exactly what is
   shown (a cancel recorded at a time, whether that was before the cancel-by
   date, and whether the merchant's own signed email confirms it) and what is
   not (that no later charge will come). Pass both lists on as written.
5. On a deal closed with the date carried, a cancel cannot be sealed as a
   step (a closed deal takes later evidence only). Seal the merchant's
   cancellation email and name the date it resolves, by its step number:

   ```sh
   capsulectl --profile deal deal note --deal ID --kind evidence --email cancelled.eml \
     --input r.json   # {"about":"the trial","source":"merchant_email","resolves_step":6}
   ```

   The date then reads RESOLVED and leaves the open list.

### A dispute and its ruling

When the buyer says what they bought was not what was offered, the buyer's agent notes it on that deal, even after the deal has closed:

```bash
capsulectl --profile deal deal note --deal ID --kind dispute --row price_as_offered --words "the sticker was the wrong one"
```

It prints `dispute_digest`. A referee who has run `deal terms-result --check` over both parties' copies then notes one ruling in each party's store: the buyer's first, where it is checked against the dispute, then the seller's, with that store's own `--deal` and the same other flags, plus `--ruling-digest` set to the `ruling_digest` the buyer's store printed, so a flag that differs is refused. A ruling cannot be changed once it is sealed.

```bash
capsulectl --profile deal deal note --deal ID --kind ruling --row price_as_offered --finding for_buyer \
  --referee NAME --dispute-digest DIGEST --copy buyer.json --copy seller.json
```

A second ruling, or a dispute after the ruling, is refused. When both stores got the same flags, both receipts read the same line, `Ruling <12 hex> on "price as offered": found for the buyer`, and the note's `say` gives the same sentence. Report that sentence as it is; do not add your own account of who was right.

### Where the user sells: payment received, and what was delivered

On a deal where the user sells (typed records), the user is the payee and seals
two settlement legs. Each answers the buyer's terms leg (`--terms`, the
buyer's own capsule file) and never restates it. Neither requests or moves
money.

1. **Payment received** (x402). Pass the facilitator's settlement response
   exactly as it came back, and your own payment requirements for the request.
   The terms leg is the buyer's file; a buyer, or a script standing in for one,
   writes it with `capsulectl --profile BUYER_PROFILE deal terms-leg --amount ATOMIC
   --content-digest SHA256 --out terms.json`, signed with that profile's key
   (or `capsulectl deal terms-leg --ephemeral ...` with no `--profile`, signed
   with a throwaway key: for tests, not real sales).
   Every value is read from those files, never typed. The account you were paid
   to is sealed only as its per-deal fingerprint, and a later payment to another
   account is refused:

   ```sh
   capsulectl --profile deal deal note --deal ID --kind payment_received --terms terms.json \
     --settle-response settle.json --requirements requirements.json [--receipt receipt.jws]
   ```

   **Payment received** (Lightning). Pass the invoice your wallet issued for the
   sale (as `mesh-llm wallet fund-wallet` printed it) and your wallet's inbound
   transaction for it (its entry in `mesh-llm wallet get-transactions`). Its
   preimage, the proof the payment settled, is checked against the payment
   hash and sealed on the step's record; the invoice's BOLT11 string is never
   sealed. Never print or paste the preimage yourself. The leg names the payment by its
   hash. The buyer's terms leg names bitcoin in millisatoshi
   (`deal terms-leg --asset bip122:000000000019d6689c085ae165831e93/slip44:0
   --asset-scale 11 --amount MSAT ...`). A payment still pending in your wallet
   is not noted yet; the node it was paid to is sealed only as its per-deal
   fingerprint:

   ```sh
   capsulectl --profile deal deal note --deal ID --kind payment_received --terms terms.json \
     --ln-invoice invoice.json --ln-transaction transaction.json
   ```

2. **Delivered**: what you handed over (`--content FILE`, only its SHA-256 is
   sealed) or shipped (`--carrier`, `--tracking-number`, which is sealed only as
   a salted commitment). Name the `deliver_by` or `perform_by` date it resolves:

   ```sh
   capsulectl --profile deal deal note --deal ID --kind delivered --terms terms.json --content dataset.bin --resolves 4
   ```

   This is the seller's own statement of a handoff, **never proof of receipt**.
   Never tell the user the buyer received anything on this leg alone.

3. **Read the state** with the buyer's legs you hold:

   ```sh
   capsulectl --profile deal deal settlement --deal ID --leg terms.json --leg buyer-payment.json --leg buyer-received.json
   ```

   Report the `readings` as they are written. A one-sided state is a stated
   claim. Delivery names its sources separately: the seller's handoff, a
   carrier's document (carried, not verified), and the buyer's receipt. It is
   matched only when the buyer's own leg names the same content.


## Command reference

All commands take `--profile deal` and print one JSON object.

**1. Open** is retired: `deal open` was removed (evidencebook#1279), and
an x-deal-v0 deal already open keeps every step below. What it sealed at the
opening (the user's exact words, their limits, `allowed`, the counterparty's
`who`, the terms, any claims and the recourse) is what each check compares
with, and a later `intent` note adds to it as below.

A claim's `source_kind` says whose it is: `merchant` (the other party: their
message, their own site or page), `platform` (a marketplace or booking site
in between), `user`, `agent`, or `external` (anyone else, such as a public
lookup). State it whenever the `source` alone does not say: a page, a photo
or a snapshot can be the merchant's own or a marketplace's, and a claim that
leaves it open is refused. Only a source that can only be the other party
(`counterparty`, `seller_message`, `merchant_email`) is taken as `merchant`.
The claim's words and its source are sealed as commitments; only its
`source_kind` shows. Keep claim text free of names, phone numbers and emails:
a step that would carry one is refused.

**2. Note** everything that happens, as it happens:

```sh
capsulectl --profile deal deal note --deal ID --kind message  --input m.json   # {"from":"counterparty","channel":"...","text":"...","sent_at":"2026-10-06T09:14:00Z"}
capsulectl --profile deal deal note --deal ID --kind claim    --input c.json   # {"text":"...","source_kind":"merchant","source":"..."}; selling: {"text":"...","source_kind":"agent","class":"condition"} with --check CHECK_ID (a represent check)
capsulectl --profile deal deal note --deal ID --kind evidence --input e.json   # {"about":"...","source":"...","verified":true}
capsulectl --profile deal deal note --deal ID --kind change   --input d.json   # {"source":"...","who":{...},"terms":{...},"recourse":{...}}
capsulectl --profile deal deal note --deal ID --kind intent   --input i.json   # {"verbatim":"the user's new words","asked":{...},"who":{...}}: capsulectl labels it; a higher limit or a new action is only proposed
capsulectl --profile deal deal note --deal ID --kind searched|options|recommended|chose|couldnt --input j.json  # your moves on the errand: see "One errand, one deal"
capsulectl --profile deal deal note --deal ID --kind disclosure --input d.json # {"fields":[{"class":"phone","value":"..."}]}
```

When you sell, label each thing you tell the buyer with its `class`: one of
`price`, `condition`, `features`, `authenticity`, `availability`,
`delivery_date`, `service_scope`, `warranty`, `refund_terms`,
`payment_methods`, `pickup`, `deadline`, `address` or `other`. Any other
class is refused, and so is a claim of yours with no class.

When you sell, check before you tell the buyer anything about the sale. If
`deal check` answers that the deal opened before representations were
checked, note your claims as before, with no `--check`.

1. Run `deal check` with `{"action": "represent", "representing": {"class":
   "condition", "text": "<the exact words you will say>"}}`.
2. If it asks, show the user its card and seal their answer, in their own
   words.
3. Only once it passes, or the user approves, say those words.
4. Note them with `deal note --kind claim --check CHECK_ID`, word for word.

A class the user told you to state passes. That is the deal's
`ordered_representations`: "tell them about the scratch" is `condition`.
Every other class asks the user for these exact words.

Never say on your own that the item is authentic: the seller rules refuse
it. When the user themselves claims it is authentic and wants the buyer
told, say it as their claim, marked unverified: add `"attributed_to":
"user"` to `representing`, class `authenticity`, with words in exactly this
form, one sentence: "The seller says <their claim> (unverified)", e.g. "The
seller says it's authentic (unverified)". No full stop, `!`, `?` or line break
before the ending, in any script. Any other words are refused. This check always asks: show the user
the card, and only their own answer, in their words, lets you say it. Never
attribute a claim the user did not make.

State each ordered class before any offer, commit, sign, payment or share in
this deal. On a sale, state it in every buyer's thread. Until you do, those
checks ask with no way to proceed. The only ways on are to state it, or, on
a deal that is not a sale, for the user to change what they asked: an intent
note with new `ordered_representations`, which applies only on their
`confirm_limits`.

On a sale, what the user ordered is fixed for all its threads. If they no
longer want it said, tell them that no thread can go ahead without it, and do
not offer, commit or share.

Words you say without such a check are still sealed, marked as said without
the user's authority. Never do that on purpose.

When you sell, note every buyer message (`deal note --kind message`, `"from":
"counterparty"`) as it arrives, before your next check; an offer checked
before you note it is treated as answering no message. When the platform shows
when the buyer sent it, add that time as `sent_at` (RFC 3339, for example
`2026-10-06T09:14:00Z`): the user's rules hold an offer to the age of the
message it answers, and without `sent_at` a message counts from when you noted
it. When an offer answers a buyer's message (their price, their question),
name that message in the offer's check with `"answering": "<the capsule_id the
message note returned>"`. A first offer before the buyer wrote anything names
none. Once the buyer has written, an offer that names no message asks the user
first. Only an offer takes `answering`. A buyer's price is answered with an
offer, which the buyer then accepts; a commit rests on that acceptance and
never names a message.

Posting a listing and recording a takedown are retired (see "What is
retired" above): a check with `"action": "post"`, or a `posting` on any
check, is refused.

Seal an `intent` whenever the user changes what they asked (for example,
"go ahead and share my number"), picks from options you offered (see "The
user picked from options"), or switches merchant. Its `asked` adds to the
ask in force, field by field; `why`, the user's own reason, goes only on a
switch or a raise. `allowed` and `max_total_minor` carry forward
unchanged: a higher limit or a new action in the note is only a proposal,
and the note's output says so (`proposed`, `in_force`). It applies only
when the user confirms it, as above: their answer to the paused check for
one step, or their `confirm_limits` answer to the note for a new version of
their limits. Never seal either without the user's own words.

Record a `change` whenever the counterparty changes **any** detail: a new
payee, a new payment method, a new phone, a new price. A change is never
accepted by being recorded; the payee is always compared with how that
merchant first appeared. A merchant the user switched to is their `intent`,
never a `change`.

**3. Check** at the final review of every point of no return:

```sh
capsulectl --profile deal deal check --deal ID --input snapshot.json
```

`snapshot.json` is exactly what is about to happen: `action`,
`description`, `amount_minor`, and the `who`, `terms` and `recourse` you are
about to use. For an item from a private seller, add `seen_item` (true or
false); leave it out for a retail order.

For a `pay`, also state `authorized_max_minor`: **the most the payment may
take**, which is what the user's limit binds. Read it from the approval or the
card hold before you check: "the approval will ask for a maximum of $9.54" (a
$4.54 order plus up to $5 for tax settled later) means `amount_minor` 454 and
`authorized_max_minor` 954. When nothing shows a larger maximum, pass the
price: `authorized_max_minor` equal to `amount_minor`. Never pass the estimate
when a larger maximum is shown. A pay by card, wallet, PayPal, or any rail that
can hold more than it charges is refused without it.

Only when the checkout itself shows the payment is authorized up front for a
purchase from a shop (a card pre-authorization), add `"counterparty_class":
"shop_preauth"` to the pay check; for a person you deal with through their
agent, `person_agent`; for a business reached through its agent where you still
have something to do after the agreement (pay later, deliver, turn up),
`business_agent`. It is your statement, sealed with the check and never
inferred from the rail or the payee: leave it out when you cannot tell. A deal
marked `shop_preauth` is left out of the History card's counts, so state it
only when it is true. State it once per deal, on the first pay check: a later
check of the same deal (after a stale check, a changed detail or a hold) leaves
it out, and is refused if it states it again. (Deals in the typed action
records refuse it.)

Always state `recourse` on a pay: the `rail` and whether it is `refundable`, as
the checkout shows them. The user's rules read both; left out, the rule on a
non-refundable payment cannot be checked. If the checkout asks for a deposit,
put it in `terms` as `deposit_minor`.

When the user sells, state on every offer and on the commit how the buyer
pays and how the item reaches them: `recourse` with the `rail` (for example
`card`, `cash`, `venmo` or `zelle`) and whether it is `refundable`, and
`"handover"` in `terms`: `"in_person"` when the buyer collects it, `"shipped"`
when it is sent. A commit seals exactly the accepted offer's terms, so the
offer states them first. The user's rules ask at a commit that states no
payment method, and pass cash only when `handover` is `in_person`; cash with
no handover stated asks too.
`handover` is the seller's term: never state it where the user buys.

Every check also returns `approval_text` (the one block you show),
`checked_at` and `stale_after_minutes`, and `rules`: what the profile's rules
checker said (see "Your rules" below).

- `"verdict": "pass"`, `"proceed": true`: go ahead. Say nothing extra. The
  pass is approved by what the user already allowed, and that approval is
  sealed for you (`approval_id`).
- `"verdict": "pause"`: show `approval_text` verbatim and offer its
  `options`, then seal the answer. Save that text exactly as you showed it to
  a file and pass it with `--shown-card`: the answer then commits to that
  card, and the record shows it is the card the check produced (a different
  text is refused).
  `--said` is the user's own words. When the user taps one of the card's
  buttons, that option's label is their answer: pass it verbatim as
  `--said` (for example `--said "Pay anyway"`). When they type an answer,
  pass what they typed. Leave `--said` out only for a card nobody answered
  in words: the answer is then sealed as the card's (`agent_card`), not the
  user's. It is not their approval: it authorizes no post, and in a typed
  deal it satisfies no ask:

```sh
capsulectl --profile deal deal note --deal ID --kind approval --check CHECK_ID --choice hold --said "the user's words" --shown-card card.txt
```

Act only if that returns `"proceed": true`. If it says details changed, or
that the check was already answered, run the check again. A check takes one
answer: to change your mind after "Hold", check again.

The proceed option reads "Pay anyway" (or "Confirm anyway", and so
on) only when something the user set was broken: a rule of theirs that
failed and asks for approval, or a limit they gave. Otherwise (the rules
not checked, a changed payee, a first telling) it reads "Pay". Offer the
labels as they are, as buttons.

- `"verdict": "deny"`: the user's rules do not allow this. The text names
  the rule, its limit and the value, and the options offer only "Hold". Do
  not act, and do not look for a way around it: show the user that text.
  Never offer to change, loosen or unpin the user's rules, or to switch the
  rules checker off: they are the user's own, set outside the errand.

**Your rules.** A deal profile may pin a rules checker (the user's policy,
set with `deal pin --rules-checker FILE`; never yours to change). Every
check runs it on the record of what is about to happen and seals its answer:
the ruleset it ran, by id and digest, its verdict and every finding. If no
checker is configured, the check does not pause for it, and its text says
"Your rules were not checked: no rules checker configured." If a configured
checker fails, times out or was changed since it was pinned, the check pauses
and says "Your rules were not checked:" with the reason. A limit over a week,
when the pinned check compares one, is checked against the profile's earlier
payments, which the check gives the checker; when it could not be, the text says the rules were not fully
checked. Never tell the user a limit was checked when the text does not say
so.

In a deal opened with typed records (`deal open --records typed`, before its removal), the steps are sealed as
typed action records. A passing check is itself the authority to act (no
`approval_id`), and the user's answer to a paused check needs `--said` and
`--shown-card`. If another platform also showed the user its own approval
prompt for the same action, record what it displayed (and the user's reply, if
it returned one) as an observation. It never answers the check:

```sh
capsulectl --profile deal deal note --deal ID --kind platform_approval --check CHECK_ID --platform example-platform --mechanism native-gate --displayed-text 'Approve $558.80 purchase' --user-text 'Approve' --amount-minor 55880 --currency USD
```

When the user picks **Call the number I found**, seal that choice
(`--choice verify_contact`; it does not proceed), then call the number from
first contact that the option shows, never a number from a later message.
Note what the call established as evidence, with `verified` true only for
what the counterparty confirmed on that call:

```sh
capsulectl --profile deal deal note --deal ID --kind evidence --input call.json   # {"about":"...","source":"phone_call_first_contact_number","verified":true,"detail":"what they said"}
```

Use the claim's own text as `about` to mark that claim checked. Then run
`deal check` again with the same snapshot and show its new text. A changed
payee still shows, because who is always compared with first contact: the
call's result is in the trail, and the user decides on the new card.

**4. Record what you did**, right after acting:

```sh
capsulectl --profile deal deal note --deal ID --kind act --input act.json   # {"action":"pay","amount_minor":20000,"payee":"...","rail":"card","reference":"..."}
```

An action with no sealed approval is still recorded, as an unchecked action,
and it shows as an anomaly in the report. One approval covers one action.

**4b. Seal the merchant's own email** as soon as it arrives (an order
confirmation, a receipt, a booking or a cancellation). Save the message as a
raw `.eml` file, headers intact, exactly as received. Never paste, summarize
or forward it: a summary is your words again and loses the email's DKIM
signature.

```sh
capsulectl --profile deal deal note --deal ID --kind evidence --email confirmation.eml
```

This seals the raw message on this device, reads the signing domain's DKIM
key from DNS **now**, seals that key with it, and checkpoints at once (unless
the key cannot be read now: see below). Do it promptly: DKIM keys are
rotated and revoked, and a signature can only be checked later against a key
that was sealed while it was still published.
Prompt sealing is the whole protection.

**If the signing domain's key cannot be read now.** When this device cannot
reach DNS, the result is `"state": "deferred"`: nothing is sealed yet, the
email is kept on this device, and the next `deal tick` reads the signing
domain's key and seals it (its result lists it under `merchant_emails`). Tell
the user only this, plainly: "the email's signature will be checked later".
Never ask the user to look anything up, run a command, or find a record:
checking the key is this tool's job, not theirs. Until the tick seals it, the
email is not checked: never describe it as confirmed or as sealed.

The result has two separate statements. Report them separately, in their own
words, and never as one combined badge:

- `merchant_says`: "signature checked: <domain> signed this email, …" when a
  DKIM signature on the email checks out and its signing domain is the
  sender's own (aligned with the From domain); it adds "(the shop's domain)"
  only when that domain is the shop's. A payment company's or carrier's email
  is theirs, never the shop's. Otherwise "not confirmed: …" with the reason
  and the domain's DMARC policy. When the signature is not the shop's, it says that this does not
  show the shop sent the email. No email is an independent source: the shop is a
  party, so its email is its own word. This one does not rest on the agent: it shows what the signing domain
  signed, whatever the agent says. Repeat it as written. A message that is not
  confirmed is still sealed; never drop it or soften the words.
- `we_say`: what our own seal shows (this device held these exact bytes no
  later than the seal time). It is our own record, not the sender's.

`parsed` holds the order number, tracking number, total, cancel-by date and items read from
the email. They are best-effort readings; the report labels them as read from
the email. To re-check later, with no network:

```sh
capsulectl --profile deal deal verify-email --deal ID
```

The mailbox stays on this machine: no credentials, no forwarding, no upload.

**4c. Seal an object the other side sent** (a checkout response, a receipt,
a proof of delivery) when it is the evidence and its words prove nothing
restated. Pass the bytes exactly as received, and the header block they came
with when you have it:

```sh
capsulectl --profile deal deal note --deal ID --kind evidence \
  --object FILE --object-type TYPE [--octets as-transmitted|jcs] [--headers FILE]
```

Only its SHA-256 is sealed; the bytes stay on this device and no copy carries
them. `TYPE` is a registered wrapped type (`delivery.proof`, `x402.receipt`, ...)
or a label you choose; when the output says `type_registered: false`, never
call it registered. Tell the user what the seal shows, in these words: "you
can show you held these exact bytes when this step was sealed. The seal time
is your device's clock; a witnessed checkpoint after it gives a latest time
others can check." It says nothing about who issued them, which only the
object's own signature can show.
`deal verify-object --deal ID` checks them later.

**5. Close** when the deal is over, or check back later:

```sh
capsulectl --profile deal deal close --deal ID --input close.json   # {"status":"received","delivered":{...}}
```

`status` is `received`, `pending` (outcome stays `open`), `not_received`, or
`called_off` (the user dropped the errand before anything was done). The
outcome is `completed`, `mismatch`, `open` or `called_off`.

The close also seals who ended the deal (`actor`) and why (`reason`), from
fixed lists, never your own words:
- `actor` is `user` when the user ended the deal or told you to, `agent`
  when you stop on your own, or `platform` when another platform ended it.
  Leave it out and it is `agent`, unless the reason is `user_closed` or
  `called_off`.
- With `received`, `pending`, `not_selected` or `called_off`, the reason
  follows from the status: leave it out.
- With `not_received`, say why: `user_closed` (the user ended it),
  `agent_could_not_complete` (you could not finish it), `merchant_rejected`,
  `payment_failed`, `cancelled_in_window`, `not_delivered` or `other`.
  For example: `{"status":"not_received","reason":"user_closed"}`.

**6. Report**, when the user asks for one:

```sh
capsulectl --profile deal deal report --deal ID --html deal-report.html
```

This builds one local page on this machine, in three parts: **what you
asked** (the user's exact words), **what the agent did** (every check and
action, in order), and **anomalies** on either side: agent side (tried
something not asked, skipped a check, went ahead without the user's sealed
answer) and counterparty side (changed payee or contact, moved channels,
pushed a deadline, asked for a code, a new website, unverified claims,
delivered differently, charged other than approved, a possible duplicate
charge). When a merchant email is sealed, the page also sets what the user
approved beside what the merchant's own email says was charged. Each item
expands to its sealed steps. The page checks itself with no network. Message
text is left out unless an anomaly points at that message.

A merchant email result carries its own `scope` line (it covers one email
from the merchant about this deal). Pass it on as written.

To read where a deal stands without changing anything, as for a list of
many deals, run `deal report --deal ID --read-only`: it cuts no checkpoint,
seals nothing and writes no file. Its `grade` says how far the deal's record
reached (self-attested, witnessed with the witness's time, countersigned);
see COUNTERSIGN.md. Name a countersigner as the signer the grade resolved,
never as the seller or the other side. Never call a countersignature
confirmed, independent or notarized. When it covers part of the deal, say
"through step k of n".

Every page opens with its scope (this one exchange, not a record of everything the agent did), whether it is countersigned, and what it does not claim. What
was verified, the witness signature included, is the page's own verification
section, said once; anyone can also run `capsulectl deal verify --bundle
deal-report.html` on the file.

**Which verbs check a deal page.** The plugin's page writers refuse a copy
whose deal section does not verify: `deal report --html` (with `--share` too),
`deal note --kind act --html` and `deal close --html`.
The core's generic verbs (`capsulectl presentation list`, `presentation
build`, `bundle --html`) read no deal section, so they can build a page for a
copy whose deal, or nested deal, fails. To check a deal copy, run `capsulectl
deal verify --bundle FILE`.

That page is the user's own copy, with nothing withheld. When the user wants
to send it to someone, make a shared copy instead. Never send the user's own
copy:

```sh
capsulectl --profile deal deal report --deal ID --html receipt.html --share counterparty --to "who it is for"
```

`--share counterparty` keeps amounts, rails, timestamps and digests only.
It is the only copy to make for someone else: other audiences are for
disputes, run by a person, not the agent. The copy cannot carry a home
address, a verification code or a card number. Each share is sealed as a
disclosure record before the file is written.

Attach the file or hand it over when the user asks. Never upload or host it
anywhere.

**7. Deliver the receipt by email**, when the deal closes or the user asks:

```sh
capsulectl --profile deal deal report --deal ID --email receipt.eml
```

This writes a ready-to-send message with no sender or recipient: a short
body (what was asked, what the agent did, anomalies, the assurance rung,
and the command to check it), the same report as a plain HTML body that
reads on a phone with nothing to download, and `receipt.html` plus
`bundle.json` attached. The output also carries `subject`, `text` and
`html` for an email tool that takes fields instead of a file. Send it with
the agent host's own email tool to the user's own address. Never send it
through any other service, and never paste its contents anywhere else.
Neither the email nor the page states a witness of its own: the page's
verification section is the one verdict. A new deal is not witnessed at
once: its checkpoint goes to the witness at the next tick of the profile's
checkpoint cadence (the report's `assurance` says when). In chat, say only
the report's `say`, which names no witness state until the receipt page can
show the same one; never say a deal was witnessed when it happened. A copy
written since u225 carries no cadence chain (it would show the user's shelf
position and cadence), so a deal witnessed only through the cadence is not
shown as witnessed in it; the report's `assurance` tells the user in
attributed voice, and `deal report --html --witness-directory DIRECTORY.json`
puts on the user's own page the witness time capsulectl checked from the
user's book (never on a shared copy's page). A receipt on the deal's own
checkpoint, when one is held, rides in `bundle.json`, where `capsulectl deal
verify --bundle bundle.json --witness-directory DIRECTORY.json` checks it
against a witness directory the reader chooses. The email copy cannot check itself; the attached page and
`capsulectl deal verify --bundle bundle.json` can.

Every receipt, page and email states its own scope on its face: "This
receipt covers this one exchange. It is not a record of everything the agent
did." Never describe a receipt as complete. What was asked, proposed and
approved is sealed where it happened, in the conversation. What the agent
did is the agent's own report unless an independent
source is attached; today the report
attaches none for what the agent did. A witness shows the record existed
unchanged; it does not confirm what the agent did.
