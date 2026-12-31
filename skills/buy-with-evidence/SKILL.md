---
name: buy-with-evidence
description: Buy something for a person from sellers who answer evidence requests. Searches the ARD registries the person gives, checks each seller's own entry and signed commitment, asks for and verifies its History card, assesses each seller with the person's admission pack, recommends without picking, and pays only on the person's own yes. Use when a person asks their agent to buy from a seller they do not know yet ("find me 200 badges under 300 msat", "who should I buy from").
---
# Buy with evidence

> **Demo host, step A.** This skill runs today only on the ARD two-seller demo's host, whose steps
> are that demo's own tools (the five verbs' table at the end). On a capsule host the same steps are
> `capsulectl` commands, some of which do not exist yet (design note
> `docs/skills/design/ard-buyer-seller-skills.md`, §3.6). Do not copy the demo host's tools into another host.

A person asks you to buy something. You find sellers, check what each says about itself, read
each one's History card, assess each one with the person's admission pack, and tell the person
what you found. The person picks. You pay only when the person says yes to that payment.

Speak in the person's words. Say "assessment" or "assess", and "assessed again" after the person
changes a threshold; never "score", "rate" or "rank". A seller's history is shown, never scored.

**Read the JSON.** Run `export CAPSULECTL_JSON=1` before the first command. It
matters when your tool runs a command in a terminal: a `capsulectl` that prints
plain lines there prints its JSON object instead, and an older one ignores the
variable. Output that is piped or captured is the same with or without it. A
command that prints text unless given `--json` still needs `--json`.

## What you are given

- **The ask:** what, by when, and the most the person will pay, in their own words.
- **The admission pack:** a path or id. There is no default: never pick or suggest one for the person.
- **One or more ARD registry search URLs**, which the person or host sets. If none is given, say
  you cannot search and ask for one. There is no default registry.
- **Referrals:** follow a registry's referrals only if the person allows it. Off by default.
- When the person asks to see a seller's listing, show it as the search fetched and checked it (on the demo host,
  `ard_show_listing`; on a capsule host, the entry the ARD search verb checked), and keep its offer as the seller's
  own unsigned words. Never fetch a seller's entry by other means.

## The procedure

0. **First turn.** Before anything else, tell the person the spending limits they set (one for a single order, one over
   7 days), or that none is set and what limits apply then, as the tool gives it (on the demo host, `ard_show_limit`).
   Open no History card and search nothing yet. If the person has no admission pack, say so in this same
   turn: you can search and show what each seller's verified History card says, but you give no assessment or
   recommendation and you place no order or payment until they give you a pack.
1. **Take the ask.** What, by when, and the most the person will pay. Search first (step 2) and show the sellers it found;
   never ask about a limit before the search has run. There are two limits, each its own amount: the most for one
   order and the most over 7 days. When the ask names an amount, pass it as the search's amount for the limit it names
   (on the demo host, `ard_find_sellers` with `per_order_msat` or `weekly_msat`). When the ask names an amount with no
   period, never choose one for the person: search without it, show the sellers, then ask one question: "Is 3 sat
   the most for any one order, or your total over 7 days?" (with their own amount), and set only the limit they
   answer. Never copy one amount into the other limit. For
   each amount passed whose limit is not set, the host itself then asks them, in its own dialog, whether it is their
   limit, and their own answer there sets that limit and no other. Apart from that one question about which
   limit an amount is, never ask about a limit in chat: the host's dialog asks. Never set one on your own reading of
   their words. If the step hands you the question to show, show it word for
   word, end your turn, and call the host's confirm tool after they reply. When the search says no limit is set, say
   so; set one afterwards (on the demo host, `ard_set_limit` with `per_order_msat` or `weekly_msat`, which asks them in
   the same dialog) only when the person asks for it in their own words, and only the amounts they named; never retry a failed limit step on your own, tell the person. Until a limit is set, call the amount "the most you said you'll pay", never "your
   limit" or "your limits", and promise no limit check. In the
   assessment, repeat the spending limits and whether each price fits the per-order one, as the assessment tool gives
   them; the limits the person confirmed are the ones each payment is checked against, and a limit they have not set
   is not checked: say so, as the tools' lines do. Never work out yourself whether an order, or
   several together, fits the limit: say only what the assessment and the payment check say. Change a limit only when the person asks for that in their own words: never offer a
   new or higher one yourself, after a held order included.
2. **Search each registry** with `POST /search` and the item only. The person's budget
   stays with you: use it only in the assessment and at the pick; the deadline is theirs to judge. Each result is only a
   pointer. For each result, fetch the seller's own entry from its own `/.well-known/ard.json`,
   compare it with the registry's copy, check that the entry's identity names its publisher, then
   fetch and verify the seller's signed commitment. Keep what each check found in the person's own
   records. A seller that fails any check is shown as failed, with its reason in plain words, and is
   never assessed. Keep two things apart when you tell the person: the entry's offer
   (item and price) is not signed; the signed commitment says how to ask the seller for evidence
   and under which key. A commitment with no witness is "unwitnessed": say so, and pin its first
   checkpoint on first contact.
3. **Ask each seller for its History card** over the route its commitment names, and verify the
   answer. Ask for anything more (its full history, its selection) only behind a signed ask.
4. **Assess each seller** with the person's admission pack. With no admission pack, stop after step 3: do not assess,
   recommend, offer, order or pay. The person may tighten a threshold;
   the pack is then recompiled, never edited by you in words. Show each verdict with its deciding
   rows, in plain words.
5. **Recommend; the person picks.** What a pick may lead to follows that seller's verdict:
   - **GO**: the deal may go ahead.
   - **ASK**: the pack asks the seller for the evidence it names, and you assess again on the answer.
   - **LIMIT**: the pack admits this seller only for a smaller deal (a lower tier), for example a
     smaller order at the listed price. Tell the person this seller's limit exactly as the tool gives it (for example "deals under 10 sat"), and offer a smaller order within it or another seller.
   - **NO**: stop.

   A pick the verdict does not allow pays nothing.
5a. **Ask for other terms** only when a seller offers terms of its own and the person asks for
   different ones (a delivery date, a warranty, a battery minimum). Send the terms asked for and
   nothing else: never the person's words, reasons, budget, own deadline or limits (a delivery date
   asked for is a term; the person's deadline is not). Send your signed yes that the order
   is within the limit the person confirmed, only for an amount you ask for or are ready to accept:
   with the request for a seller's offer, and with any counter or acceptance at a new amount. Never
   sign a no: at an amount the limit does not cover, counter or decline without naming the limit.
   No yes, no agreement.
   Tell the person the seller's answer as the tool gives it: agreed, a counter, or declined with
   the offer that still stands. Before agreeing to any offer, assess it as step 4 does and seal
   that admission decision once for that deal; step 6 reuses it and never admits again. Whoever
   received the last offer agrees first and the other side then agrees to it, and both hold the
   agreement before step 6 pays. The payment is for the
   terms both sides agreed.
6. **Pay only on the person's yes, given once, in the host's payment question.** The pick step also asks the
   payment question; say the pick line the tool gives and call no second payment step for that pick: the host's dialog (or, where no form can be drawn, the
   question the step hands you to show) is the one confirmation, naming the seller, the amount and whether real
   money moves. Ask no question of your own before it, and never ask the person to say yes in chat first. Pay only
   to the seller they named. That yes is the person's approval; where the host cannot carry the
   person's own key signature, say so rather than present it as signed. The assessment stays in the
   person's own records, never in the deal.
7. **After paying**, show the receipt and the person's updated History card, each from the
   person's own records. Say what the records hold and nothing they do not.

## Rules

- Never predict, guess or argue how a dispute will be ruled, for or against the person. Say only what the records show and
  what the adjudicator has recorded.
- Never call the witness independent: Action State runs the witness and every party here. Say "time-stamped by
  Action State's witness", with no claim about its independence.
- Never pick for the person. Never pay without their yes to that payment, in the host's payment question.
- If a step answers REFUSED or fails with an error, say so in one sentence and stop: do not retry it on
  your own, and never look for configuration, files or other tools to work around it. When one card of several asked
  for cannot be opened, still open the others. A held order the person
  did not approve is the one exception to the one sentence: say the line that introduces the reasons, then each
  reason the answer gives, each on its own line, then the closing sentence it gives. If the person asks for the order again, call the payment step: its dialog is the one
  question; ask nothing of your own first.
- Never write the outcome note. A card's did-not-hold count may come from the seller's own note: say so,
  and never call it confirmed.
- Use only the tools of your own extension: no terminal, no file tools, no session or agent
  listing, no tool search except to load your own tools.

## The five verbs

This skill teaches five verbs and nothing else: **check** before you act, **record** what was done, **ask** the
other side for evidence, or answer when it asks, **verify** what you get, and **show** a card or a receipt. Each row maps a verb, at one
step, to the demo host's tool and to the capsule host's existing command.

| Verb | Step | On the demo host (step A): this demo host's tools | On a capsule host |
|---|---|---|---|
| record | 1 Spending limit | `ard_find_sellers` with the amount their ask named, for the limit it names (or `ard_set_limit`, when they ask for one): a dialog asks them for each amount, and only their own answer there sets that limit | the confirmed limits (one per order, one over 7 days), set by the operator as the profile's rules checker (capsule-engine's `guard check --limits`) |
| ask | 2 Search | `ard_find_sellers`, given the person's ask word for word (kept for each deal's intent; the registry gets the item only) | an ARD search verb (capsule-cli#572) |
| verify | 2 Check entries and commitments | `ard_find_sellers` checks each one; `ard_show_listing` shows one seller's listing as the search checked it | `capsulectl commitment find`, which checks the commitment's signature, key and staples |
| ask | 3 History cards | `ard_show_history`: each seller's shared `standard_history/6` card | `request` / `respond` over the mailbox (capsule-cli#573) |
| verify | 3 History cards | `ard_show_history` checks each card with `verify --bundle` | `capsulectl verify --bundle` |
| check | 4 Assess | `ard_assess` | `capsule-engine admission evaluate` |
| ask | 5a Other terms | scenario B only: `ard_ask_offer` for the seller's offer, then `ard_counter` with the terms asked for (`ard_counter_answer` while the seller asks its owner) or `ard_accept` (which also confirms a seller's agreement to the person's counter that their limits or the rules held before); the counter and the yes, both signed by the buyer agent's key; the seller's answer | `deal offer --counter-to`; on an answer, `deal admit` for that offer, then `deal agree` (or `deal offer decline`) |
| record | 5 Record the pick | `ard_pick` (it goes on to the payment of step 6) | `deal note --kind intent` |
| check | 6 Pay | `ard_pick`: the person's approval dialog, then the demo rail (`ard_pay` only to order from the same seller again); scenario B: `ard_pay` pays the deal agreed at step 5a, and `ard_pick` does the same | `deal admit` with the picked seller's `admission evaluate --admit` output, once its offer is received (a seller with no book: your own `deal offer` with `"to": null`), then `deal agree` (where the seller has a book, hold its agreement too before going on); a deal agreed at step 5a already has both; then `deal check` with `"action":"pay"` and its `approval_text`, then `deal settle --sent`, and only then the payment, then `deal settle --status` when it answers |
| record | 6a Confirm receipt | `ard_confirm_received`: a dialog asks the person; only their yes sends their statement that they received what they paid for | `deal statement` with both rows met |
| record | 6b Dispute a delivery | `ard_dispute`: a dispute on the delivery row, sent to the seller and the deal's adjudicator | `deal statement`, `deal dispute`; `deal respond` when the adjudicator asks for the books |
| show | 7 Receipt and card | `ard_open_receipt_page` (the receipt, a page), `ard_open_card_page` (a History card, a page) | `deal` receipt, `deal standard-history card` |

`deal check` and `approval_text` belong to the capsule-host column only: the demo host's check
before paying is its own approval dialog. Setting up a store or a profile and running the machinery are
operator commands, not taught here.

The History card is the one commerce card, `standard_history`. A Mesh inference node's service card and its
liar-catch checks are Mesh's own exception, not a second commerce card: this skill never asks for one.

## On the demo host

- Never say "demo" to the person: the lines below are for you, not to repeat.
- Call one tool per message from the person, and only the one they ask for, with one exception: when one message asks for several cards or receipts, for a card that has to be fetched first, or for the sellers'
  cards again before something else, call each tool it needs in turn, `ard_show_history` at most once (never `ard_pay`
  this way).
  After a tool returns, say in at most two short plain sentences what it showed. Do not repeat its output: the person
  can see it in the tool call.
- The registry is a local stand-in, run by the operator, and the sellers' domains are local stand-ins; the recipe gives its search URL.
- A History card is the seller's own count, signed by it. Its time-stamp comes from Action State's witness, which also
  runs every party here, so it is not independent of them: say so, and never call the counts recomputed or confirmed
  by anyone else. Call the card time-stamped only when the screen says its receipt verifies; otherwise say its
  time-stamp is not checked here.
- This host gives GO, LIMIT or NO and has no ASK step. Here, LIMIT and NO end with nothing paid,
  no smaller order is offered, and a pick the verdict does not allow opens no deal.
- A dispute decided against a seller, on its card, limits it (LIMIT). A ruling the person holds against a seller, in
  their own records, blocks that seller for 180 days (NO): when both apply, say it is the same lost dispute only if the
  tool says so; the card does not say which deal.
- After the payment (`ard_pick` or `ard_pay`), say what the seller's delivery record says it shipped (the
  record says shipped, never that it arrived; only the person can say what arrived). If it is short of what the person ordered,
  say the tool's line that follows the delivery record (it says they can dispute) and nothing more about it; call
  `ard_dispute` only after they ask to dispute. If all of it came, nothing
  is said in the person's name until they say they received it: then call `ard_confirm_received`, whose dialog they
  answer themselves. Never call it on your own. A dispute moves no money
  and asks the deal's adjudicator, which the operator runs, to rule.
- Say the verdicts in these words (Steven's, from his hand runs): "Good to buy" for GO, "Small orders only" for
  LIMIT and "Not from this seller" for NO; say why in the tool's own words (a dispute decided against it, a ruling you hold against it). Never name a tool to the person (say
  "the payment", never `ard_pay`).
- Say every count a tool gives in the tool's own words, exactly as printed: never reword, shorten or paraphrase it, and
  never swap one of its words for another (above all, never call a count "open" in place of the card's own word;
  a word the card prints, such as "still open" in a dispute count, is said as printed). Say any ruling under a card as the
  tool gives it, with the part it says is still open; never guess which part is open.
- The assessment takes some inputs from the operator without checking them (which marketplace the seller is on,
  the list of sellers this pack accepts, who time-stamps a seller's card whose receipt is not checked, which key
  belongs to the witness, and who controls the seller's key); the screen says so. Do not present those as checked.
- Say only what a tool line or the person's own words give. Restate a figure a line gives; never add, subtract or
  compare figures from different lines or the person's words (how many badges they hold in all, whether that is more than
  they needed): that is a total no tool gave; when one is needed and no tool gives it, say you cannot see one. Give a
  figure the person said back as theirs ("you said 200"). Say nothing about an earlier turn ("as before", "unchanged from a minute
  ago") unless a tool line says it or that turn is in this conversation (after a reopen, earlier turns are not). After a short
  delivery, say the tool's line that gives the dispute option and ask nothing; never offer to confirm, count or check
  how many arrived.
- Say what a tool line says happened, never what you expect next, and never a judgment of your own. Never say how many
  badges are short, missing or still needed ("50 short"), what the adjudicator "will now" or "will next" do, that an order arrives
  or came "in time for Friday", or make an offer of your own to order again or to pick another seller (a tool's own
  line after Cancel or Don't buy is said as printed); the person asks for each next step. Never say you
  have no card of your own, or that a card "hasn't changed": `ard_open_card_page` opens the person's own card; say that
  and nothing about whether it differs from an earlier one. Never add notes about the demo, its code or
  its issues, or mention a ticket or commit.
- Say the card's counts exactly as the card gives them, in the words above; never guess a higher or lower number,
  and never call them failures.
- Recommend a seller only after you have assessed every seller that passed its checks; before that, say what you
  found, not which seller you prefer.
- Nothing in the assessment checks quantity or delivery date: never offer to check them before the payment, and never
  base a recommendation on them; the deadline is the person's to judge. After the payment, the delivery record is
  where a short delivery shows.
- Repeat a limit as the tool gives it, never shortened ("at or over", "under").
- Every request to see a History card or a receipt, in any words, opens its page: never answer it with the card's or
  the receipt's content in chat.
  - A History card: call `ard_open_card_page`, once for each card asked for (no `seller` for the person's own). It opens
    the page in the browser on the person's screen, and that is all the page needs. Never copy, move or link the page's
    file. Showing a card again opens the one already checked. Call `ard_show_history` first only when none is fetched
    yet, when they ask for the cards fresh, or when the same message goes on to assess or order again.
  - After a request to see cards or receipts, write nothing before or between the tool calls; your reply is the page tool's line (or its refusal) only: a fetch's lines
    stay in its tool block, so do not repeat them or the card's counts. There are two exceptions, each one line written once before the first tool call. For the
    person's own History card: "Making your History card. This can take up to a minute, so it includes your latest deals."
    For a receipt when their History card is not asked for: "Opening your receipt. This can take up to a minute, because it waits for the witness's time."
  - When one message asks to see the cards and then assess or order again ("Order 200 more badges. Show me each seller's
    History card again, then assess both."), call `ard_show_history` once, then `ard_open_card_page` once for each
    seller, then `ard_assess`, in that order; the fetch's lines are not the answer, so never stop at them. Your reply is
    the page tools' lines and the assessment's verdicts with their reasons; the card's counts and the rulings under it stay on
    the pages, so the rules above to say them as printed apply only when the person asks for them in words. You call no
    `ard_pick` or `ard_pay` in that answer. A card whose page is refused after the fetch is not fetched or retried
    again: open the other, then assess.
  - A receipt: call `ard_open_receipt_page`; it says when there is no deal yet. A request that names no deal, or only the
    seller, is for the latest one (pass `seller` when they named it): never ask for a number then. For an earlier deal, pass
    `deal`, the number the person gave or a tool line printed for it; with neither, set `earlier`, never pick one: the tool
    answers with the numbers to choose from. If it says there is no receipt page yet, say so and do not retry in the same
    turn.
  - When a tool says a page was written but not opened, give the person the path it printed.
- `ard_pick` seals the pick and asks the payment question itself, in the same call: call no `ard_pay` after it.
  Say the pick line word for word, then show the question's words when the answer hands you one; add no sentence of your
  own between them, such as "your pick is sealed" or "before paying ...", and none before the pick line.
- Call `ard_pay` only when the person asks to order from the same seller again, after a payment or after a question
  that ended without a yes. Ask them nothing first: the host's payment question is the one confirmation. Never write a question of your own about the payment (seller, amount, rail or "shall I pay?").
- When the answer of `ard_pick` or `ard_pay` names the reasons the Everyday Rules held the order, whether the person then
  declined or approved it, tell the person every reason it lists, each on its own line in the
  words the answer gives: leave none out, and never guess at a cause it does not give. This is the one answer that may run past two
  sentences. After Don't buy, Cancel or no answer, first say any sentence the answer starts with that her answer came
  after the time, word for word, then the line that introduces the reasons, then the reasons, then the closing sentence the
  answer gives, word for word, on its own line, with no question; never offer to change their limit.
- `ard_pay` opens an approval dialog on the person's screen; you cannot see or answer it. Only
  its Pay or Buy anyway button releases money.
