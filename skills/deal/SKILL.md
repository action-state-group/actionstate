---
name: deal
description: Use when acting for a person to place an order, make a payment, buy, book, subscribe, sign, cancel, sell or share private details, including checkout at a familiar shop. Also use when answering a question about a particular recorded deal, checking something against it, getting evidence or showing its receipt. General shopping advice and questions about a shop's return policy do not need this skill.
---

# Deal

You have a record of what was agreed. You read, notice and judge; the record remembers and can be checked by others.

Whenever what you are about to say or do depends on a recorded deal, ask the record. Your own reading is not a substitute, and the record is not a substitute for your reading. If the two disagree, say both.

Say which part rests on the record, which on your reading, and what nobody checked.

Before money, a commitment or private details leave, the program has to let you. If it stops you, don't go around it.

Each result tells you what was compared and what you can do next. Decide with that.

## Ask the record

Use the person's deal profile throughout. Commands below start with `capsulectl --profile deal deal`, replacing the profile name if necessary. Set `CAPSULECTL_JSON=1` for commands run in a terminal. Read the answer before deciding what to run next.

Use the smallest question that answers what you need.

When a paper or a message says something about a recorded deal, ask before you rely on it: `deal check --ask --input FILE`, stating only what the paper says. It records nothing and allows no payment.

- Find a deal with `deal list --json`. Use the returned description and state. Keep the deal id for subsequent calls. Look up payments recorded afterwards with `deal found-later list`.
- Read one deal's outcome with `deal report --deal ID`. For the payment records on both sides use `deal settlement --deal ID`.

Read the whole thing yourself, including details the program cannot compare. Say what matters to the person's decision. If something differs, follow the answer to keep the evidence and resolve the difference before relying on it.

Reuse a current answer that already covers the question. Don't infer agreement from silence, fill a gap from memory or run another check just to obtain a longer answer.

## Buy, pay or book

For a new deal use x-deal-v1. For an existing deal start where its record leaves off. Keep one deal for the errand with that party. The steps below apply wherever the action happens, including another tool or agent.

### 1. Establish what the person wants

Know what they authorized, their limits, who they are dealing with, what they will get and what recourse they have. Read the actual terms. Include the cost of fulfilling the order and any amount that can be taken beyond the quoted price.

Ask together about the open points that affect money, commitments, new disclosures or something hard to undo. Use decisions the person has already made while they still apply. A guess or the other side's words cannot decide for them.

Before the first offer, establish which admission rules the person chose from their instructions or what they told you. A known shop needs them too: a buyer with none stops before the offer and is told so. If they have none, stop before entering their details or making an offer. Explain what is needed. Never pick, invent, edit or obtain rules on your own.

Open [Setup](references/setup.md) for a new profile or a pack that needs approval. At an ordinary web shop open [Shop](references/shop.md) before reading its pages.

### 2. Record the offer and the request

Make the offer with `deal offer --input FILE --out FILE`, or keep the other side's offer with `deal receive FILE`. Use the actual terms, price in minor units, currency, chosen pack digest, agreement deadline, obligations, due dates, dispute windows and agreed referee arrangements. See [Commands](references/commands.md) for the input.

Use the other side's key when it keeps signed records. Otherwise use `"to":null` and keep the file locally. Share only the proposed terms. Keep the person's words, reasons, budget, private deadlines and limits to yourself. A first offer needs their permission too.

Keep the returned `deal_id` as `ID` and offer digest as `OFFER`.

Record the request immediately, before admission or agreement.

```sh
capsulectl --profile deal deal note --deal ID --kind intent --input intent.json --opening opening.json
```

The opening identifies the deal, the other side and the way back. The intent holds the person's exact words, what they asked for, allowed actions and limit. Ask for a missing limit unless they explicitly chose none.

Record their subsequent choices or changed instructions as intent. Keep your own choices separate. Never attribute a choice to them because it seems obvious. A higher limit or wider authority needs their own confirmation. Use [Commands](references/commands.md) for the fields and changes.

### 3. Admit and agree

Under the person's approved retail or business rules run `deal admit --deal ID --pack PACK`. Include `--card FILE --card-anchor FILE` whenever the shop supplied a History card. Never omit an inconvenient card. For other admission rules follow [Commands](references/commands.md). When the answer says `"retryable": true`, run the same command again only when the person says so.

Continue only on admission. Give the actual reason for a refusal and wait for the person's decision. Never change a limit yourself, substitute a decision or start over to escape a refusal.

Run `deal agree OFFER --out FILE`. With two books the recipient agrees first, the offerer receives that agreement and agrees, and the recipient receives theirs. Keep incoming files with `deal receive FILE`. With one book agree alone. An agreement in your book does not establish that a shop accepted an order.

### 4. Check the action

Stop where you can still choose. Before entering private details follow [Disclosure](references/disclosure.md). At the last screen or before a consequential message or tool call, capture exactly what would happen now.

```sh
capsulectl --profile deal deal check --deal ID --input snapshot.json --summary
```

Use `pay` when money leaves, `commit` for another commitment including a booking or signature, and `cancel` for cancellation after agreement. An offer uses `deal offer`. A disclosure has its own check.

Give the actual party, terms, amount and recourse. Include every agreed condition again, using what you see now. Use the merchant's domain, never a payment processor's. Check the total including fees, tax and delivery, the maximum authorization, the payment reference and where the money will go. Never substitute the agreed destination for the one now requested. See [Commands](references/commands.md) for the fields.

Have a delegated task stop before the action and return these details. Run the check yourself or have it follow this skill on the same profile. Preserve the host's own confirmation.

### 5. Ask and act

Follow the card rules below. Act only on `"proceed":true` from the current check or its recorded answer. Recheck a changed action. With `"proceed":false` and a `next`, do what `next` says. Once the deal is agreed, the same check and the yes to it serve `deal settle --sent`: don't ask the person again unless it says to check again. A payment is sent within 15 minutes of the check, or of the person's yes; don't check again only because they took time to answer, and when a send is refused as stale, check again first.

For a payment first run

```sh
capsulectl --profile deal deal settle --deal ID --sent --check CHECK_ID --payment-ref-type TYPE
```

Add the reference details for that method. Only a successful new send authorizes handing the payment to the payment service. Recovery of an earlier record, including `"recovered":true` without `sent`, never does. A simulated payment uses no payment tool.

Make the authorized payment once. While pending, wait. When the service answers, record its answer.

```sh
capsulectl --profile deal deal settle --deal ID --check CHECK_ID --status settled --out payment.json
```

Use `failed` for failure. A retry needs a new check. For an uncertain payment, look it up by reference before doing anything further.

For another commitment, act once and record what happened with `deal perform --deal ID --act ACT --check CHECK_ID --observed HOW --out FILE`. Record the outcome of each obligation with `--statement ROW=VALUE` on the act when known, or `deal statement` later.

Keep evidence as it arrives. Tell the person what arrived or was counted, even on a silent result. Receipt of something does not mean acceptance. Open [Evidence](references/evidence.md) for supporting records and deadlines, and [Disputes](references/dispute.md) after a card payment, delivery or claim.

## An ordinary purchase, command by command

These are complete commands for one order paid by invoice: 12 chairs at $45.00 each. Take every value from your own deal. With them and what each prints, you need no help page and no `deal list`. Below, `deal` stands for `capsulectl --profile deal deal`.

`price_minor` is the price of one piece; the program multiplies it by `quantity`. Here `"quantity":12,"price_minor":4500` is $540. Totals go in `amount_minor`: 54000.

Which rules: `deal pack status --rail invoice` prints `state` and `next`, and once the pack is approved its `path` (PACK below) and `pack_digest`, which goes in the offer as PACK_DIGEST.

`offer.json`, then `deal offer --input offer.json --out offer.sent.json`. It prints `deal_id` (ID) and `offer` (OFFER).

```json
{"role":"buyer","to":null,"terms":{"item":"Chair","quantity":12,"price_minor":4500,"currency":"USD","conditions":{"payment_term":"net 14"}},"pack_digest":"PACK_DIGEST","agree_by":"2099-11-30T00:00:00Z","terms_rows":{"rows":[{"id":"paid_as_agreed","owed_by":"buyer","owed":{"amount_minor":54000,"currency":"USD"},"recomputed":true,"due":{"at":"2099-12-01T00:00:00Z"},"window_end":{"at":"2099-12-05T00:00:00Z"}},{"id":"delivered","owed_by":"seller","owed":{},"due":{"at":"2099-12-01T00:00:00Z"},"window_end":{"at":"2099-12-08T00:00:00Z"}}],"named":{}},"adjudicator":null,"forums":[],"witnesses":[]}
```

`opening.json` and `intent.json`, then `deal note --deal ID --kind intent --input intent.json --opening opening.json`. It prints `intent` and `step`.

```json
{"type":"purchase","who":{"name":"Oakfield Supply","domain":"oakfield.example"},"recourse":{"rail":"invoice"}}
```

```json
{"verbatim":"Order 12 chairs from Oakfield Supply, at most 600 dollars, paid by invoice, net 14","asked":{"item":"Chair","quantity":12,"currency":"USD","conditions":{"payment_term":"net 14"}},"max_total_minor":60000}
```

`deal admit --deal ID --pack PACK` prints `admits_deal`, `verdict` and the sentence to say.

`deal agree OFFER --out agreement.json` prints `agreement`, `file` and `note`.

`order.json`, before you place the order, then `deal check --deal ID --input order.json --summary`. It prints `proceed`, `check_id` (CHECK), and when it asks, `card` and `options`.

```json
{"action":"commit","who":{"name":"Oakfield Supply","domain":"oakfield.example"},"terms":{"item":"Chair","quantity":12,"price_minor":4500,"currency":"USD","conditions":{"payment_term":"net 14"}},"amount_minor":54000,"recourse":{"rail":"invoice"}}
```

Place the order, then `deal perform --deal ID --act order --check CHECK --observed order_form --out performed.json`. `--observed` is one short token, not a sentence. It prints `record_id`.

`pay.json`, when the invoice is due, then `deal check --deal ID --input pay.json --summary`. `authorized_max_minor` belongs to a payment only.

```json
{"action":"pay","who":{"name":"Oakfield Supply","domain":"oakfield.example"},"terms":{"item":"Chair","quantity":12,"price_minor":4500,"currency":"USD","conditions":{"payment_term":"net 14"}},"amount_minor":54000,"authorized_max_minor":54000,"recourse":{"rail":"invoice"},"payment_ref":"OS-318"}
```

When it asks, show `card` and record the answer: `deal note --deal ID --kind approval --check CHECK --choice proceed --said "Yes, pay it" --shown-card card.txt`, where `card.txt` holds the `card` text unchanged. It prints `proceed`.

`deal settle --deal ID --sent --check CHECK --payment-ref-type x-deal-v1.merchant_order --payment-ref-origin https://oakfield.example` prints a new `check` (SENT) and `next`. Pay, then `deal settle --deal ID --check SENT --status settled --out payment.json`, which prints `status`.

## Ask the person

Use the program's words for its findings. Give `say` once, unchanged. A `silent` result needs no narration. A `line` goes before the action when it concerns that action. Keep internal ids, rule names and instructions out of chat.

On a pause or denial, show the whole card first, once, as returned. No reassurance, rearrangement, added findings or second rendering. Include any account notice and the private earlier-deal notice as directed. A denial asks nothing. Never hold silently. Never say the person's rules were checked when they weren't: say what the card says.

Offer the actual options as buttons. Without buttons, ask one plain question without printing the option labels. A clear yes can select only an available proceed option. For an ambiguous answer ask again. When the card needs words, get those words.

Record the person's answer to this card, after they saw it.

```sh
capsulectl --profile deal deal note --deal ID --kind approval --check CHECK_ID --choice OPTION --said "THEIR WORDS" --shown-card card.txt
```

Use the exact `card` field and the words they typed or the button they pressed. Include `--shown-options JSON` if button labels differed. Never approve for them or reuse an earlier answer. A yes to an order also covers the bank account its card names. When their answer does not clearly include the account, add `--left-open bank_account`: the first payment then asks. A yes there counts for the account only when they name or confirm it; record it with `--confirms bank_account`. On hold, stop. Open [Stops and answers](references/stops.md) for a replaced card, a named website, changed limits, a promised question or a held payment.

When the person must press the button, show the passing check's `approval_text` even if silent. After an approved pause just name the button. After a no, ask them to press nothing.

## Offer the receipt

After a purchase is paid, and after a company order is confirmed, offer once for that completed step, in a message of its own.

> Do you want a receipt for this?

Never offer it before or together with a payment question. Finish that decision first. If confirmation and payment are the same step, offer once. Remember which step you offered it for. After a no, don't ask again for that step.

On a yes make the person's own receipt page.

```sh
capsulectl --profile deal deal report --deal ID --html receipt.html
```

Use a new file. Give the report's words, then the private attachment separately, without buttons. A later request can always be answered. Make a copy for anyone else only when asked, following [Reports](references/reports.md).

## When you cannot continue

Give the refusal as written and stop the affected action. Name what is missing and what the person has to do. A failed record does not establish that the action failed. Check what happened before repeating anything. Never weaken the facts to get a record accepted.

A missing, unreadable or changed record stops payment by every route. A reply to that warning is no permission to pay or start another deal. If payment may already have happened, give the reference and have the person check their bank or card.

Use [Stops and answers](references/stops.md) for recovery, including a missing checkpoint.

## Other work

Open only the guide the work calls for.

- [Selling](references/sale.md) for a sale, payment received or delivery.
- [Cancellation](references/cancellation.md) for withdrawal, cancellation, return or refund.
- [Judging](references/judging.md) for a requested model judgment.
- [Evidence requests](references/book.md) for exchanges of evidence and separate book work.
- [Expert work](references/expert.md) for checkpoints, independent checks and host audits.
- [Older deals](LEGACY-X-DEAL-V0.md) for an existing x-deal-v0 deal only.
- [Commands](references/commands.md) for the full command table.
