# The one "signed input" design: a third party's word on a deal (actionstate#3559, #3408)

Status: design note, the two principles of section 8 approved by Steven on 26 December, no code. Nothing here changes code or a
spec; the profile text still goes to Steven at its exact head.

Sources: [the issue](https://github.com/action-state-group/actionstate/issues/3559), Steven's direction to build on the
"Every key on a deal, and who holds it" table
([comment](https://github.com/action-state-group/actionstate/issues/3559#issuecomment-8098957062)) and Sherlock's reading of
it (Buzz `9a536186`, relayed by the coordinator): no new role; fill the payment company and carrier boxes, add the bank;
beside them the weaker case of a party that signs nothing for us; the agreement names which outside key counts for which row. This note drops "counts": nothing would act on it (section 1).
This is also the one "signed input" design Steven ruled for a carrier's event (#3408), a mandate, a signed email and a party
that signs but keeps no book: it follows the [seven choices](https://github.com/action-state-group/actionstate/issues/3410#issuecomment-8081171253)
and [Sherlock's answers](https://github.com/action-state-group/actionstate/issues/3410#issuecomment-8100241039).
[Steven's four rulings of 26 December](https://github.com/action-state-group/actionstate/issues/3559#issuecomment-8100354241) are taken in as rulings, not questions.
Code read at `7113b0da6`. `P` is `deal/go/dealprofile/x-deal-v1/PROFILE.md`, `P0` is the x-deal-v0 one, `I/` is
`deal/go/internal/deal/`.

## 1. The frame

A third party states a fact about one row and decides nothing. It is an outside party: a **payment company**, a
**bank**, a **carrier**, or a person's agent **provider** or wallet (a mandate). An outside word **never changes a row's status by itself**. It is shown on the row, and whoever
decides (the two sides, or the referee) weighs it. The page says how it was checked, on three plain points:

| Point | What a page says, one of |
|---|---|
| **Who said it** | signed by them / sender's signature on their email, checked by the holder's own tool / the holder's record only |
| **How it is tied to the deal** | signed over this deal (the agreement digest, or a record of it) / matched by a number a party's record states / not matched |
| **Whether the agreement names them** | "the agreement names this party for this row" / it does not (from the later step in section 7) |

The two ties are never merged. An API answer or a phone call is not a weak signed input: it is the holder's own record of
what it was told, and the words say so. A card payment reads "the bank's email says", never "the payment company signs".
"The agreement does not name this party" shows as plainly as when it does.

"Matched by reference" carries one more sentence: "the same message could also be shown on another deal". Nothing new
is needed for that reader to tell the cases apart, and no code today reads a third party's word to decide anything: the payment
check reads only the two sides' legs (`P:720-735`). So the ruling that the agreement names whose word counts for which
row comes today to showing "the agreement names this party for this row". One record shape holds any of the three (signed object, email,
API answer), which the record names.

## 2. What the code does today

- **"Built for x402 and AP2 objects" means held by digest, not checked as a payment company's word.**
  `note --object` seals `{type, digest}` of `ap2.payment-receipt`, `ap2.checkout-receipt`, `x402.receipt`,
  `delivery.proof` and others; nothing is read from the object and its signature is not checked
  (`I/deal_wrapped.go:33-41, 78-91`). The x402 payee leg reads the facilitator's settlement response and wraps the
  receipt, again without checking a signature (`deal/go/settlement/build.go:90-118`). It is sealed by the payee, a party.
- **Email.** x-deal-v0 seals a DKIM-signed email with the key record captured at that moment, and `verify-email`
  re-checks it offline (`P0:343-373`, `I/deal_merchant_email.go`). On a v1 deal `note --kind evidence --email` works
  (run at this head), but into the journal, which is never sent (`P:117`): no dispute copy carries it (since #3493 only
  the holder's own `keep` copy can carry chosen journal records, the holder's words). Noting the same
  email twice seals two records (same run). The words name the sender "merchant" and say "merchant-confirmed", which is
  wrong for a bank. Run with a processor's own signed email (`refunds@pay.example`, on a deal with another shop): it
  reads "merchant-confirmed: ... pay.example sent this email", because "confirmed" means the signature matches the
  From domain, not the deal's shop. The deal skill gives this command for current deals; only the v1 profile is silent.
- **Carrier.** A delivery record's `carrier` and `tracking` are the shipping side's statement, never shown as the
  carrier's (`P:284-287`).

## 3. What the protocols already give

| Object | Signed by | A third party can check it later |
|---|---|---|
| UCP AP2 `merchant_authorization`, [order webhooks](https://ucp.dev/latest/specification/shopping/order/) | the seller (a party) | yes, key in its profile |
| [x402 receipt](https://github.com/x402-foundation/x402/blob/main/specs/extensions/extension-offer-and-receipt.md) | the resource server (the seller), not a payment company; no amount in it | yes |
| x402 facilitator settlement response | nobody | no |
| [AP2 Payment Receipt](https://ap2-protocol.org/ap2/payment_mandate/) | the merchant payment processor; says a payment succeeded or failed, not that it was refunded | signed, and returned to the shopping agent; the pages read name no way to find the key |
| [ACP webhooks](https://github.com/agentic-commerce-protocol/agentic-commerce-protocol), [Stripe webhooks](https://docs.stripe.com/webhooks) | shared-secret HMAC, merchant side | no |
| [PayPal webhooks](https://developer.paypal.com/api/rest/webhooks/rest/) | PayPal key, delivered to the merchant | yes, but the buyer never receives it |
| The processor's or bank's ordinary email | the sender's mail domain (DKIM), when it signs | yes, if the key is captured in time |

So for a **refund**, the one payment-company signature a buyer can hold today without anyone building anything is an
email's DKIM.

## 4. The record

The agent seals everything it receives about the deal, tied to the deal id (Steven's rule); the v1 journal record of an
email already carries `deal_id` (same run). What is missing is the way into a dispute copy (#3542 requirement 4 and
requirement 10, which Steven approved: an attachment named by digest with who supplied it, in a bundle that checks
alone). There are two routes, by what the word holds, agreed with the design for a person's own documents
([#3542 version 2](https://github.com/action-state-group/actionstate/issues/3542#issuecomment-8101174674), which owns the
copy mechanism):

**Anything private stays in the journal** unless the holder chooses to open it: a bank's or processor's email, a person's own
document, a signed object that names a person, a carrier's "saw this record" (the shop does not need it before a
dispute, and sending it shows one is being prepared) and an unsigned API answer. Closed by default: the other side is never sent it (whether the holder may choose to send it before a dispute
is open, below).

- The record is the journal's `evidence`, whose v1 journey overlay keeps v0's closed body (`P:125-129`). That body is
  extended for v1 with `row` (absent for a mandate, which is about the deal), `role` (`payment` | `bank` | `carrier` |
  `provider`), `basis` (`signed` | `email` | `api`), `checked` (the first point of section 1) and `tie` (the second,
  naming the kinds of field that matched, never their values), as the holder found them. v0's `source` and `wrapped`
  stay as they are: a person's own document is `wrapped_object` with its digest and needs none of the new members but
  `row`.
- It MUST carry a salted `detail_commitment`, over the digests of the exact message bytes and, for email, of the
  captured key records, the key's source (`dns` | `supplied`) and the DMARC records. With a key the holder supplied, the
  sender is never shown as checked.
- A copy for a named reader carries it in one new member beside `book.words`, `book.attachments`, on a recorded
  yes that lists that record. The same kind of yes that opens it to a bank or other decider in a dispute can open it to
  the other side before a dispute (#3542 requirement 5), and each yes covers only the reader it names; the same holds for a shop with its processor's refund confirmation. **Open:**
  opening a private word to the other side before a dispute is not approved (Steven was asked on 26 December: "as noted"
  or "dispute only"), and the profile as merged (section 10, rule 11, #3615) lets only a decider read the dispute copy, so
  it would be a later profile change. The copy
  carries the record with its journal inclusion and checkpoint, its openings, and the content only
  where the yes opens it. The reader recomputes the commitment and re-checks the signature offline, with who supplied
  the bytes (the holder) and when (the record's `at`). The copy lists these beside the rows, each naming its row; one with
  no row (a mandate) is listed beside the agreement.
- The holder's own readiness answer reads the journal record; today it reads the book only.

What this gives up against a record both sides hold: the row's `relied_on`, both books naming the same commitment (the
other side cannot say it saw it), and the later bound from the other side's `seen`. On either route nothing independent
bounds the time without a witness receipt in the copy.

If that part is approved, when the holder opens a private record to the other side, the yes says that this cannot be taken back and that the other
side can pass it on.

**A signed object with nothing private that the other side is meant to have before a dispute** (a mandate that ties
nobody, a carrier's shipping or delivery event) goes in the deal book: a `statement` gains one member, `outside`, as it
gained `order` (`P:351`), with `row` (absent for a mandate), `role`, `basis`, `checked`, `tie` and a commitment over
the object's digest. Either side may seal one, with
empty `statements`. It is sent to the other side, which must receive it to count later records (`P:351`), the row's
`relied_on` lists it (one with no row travels with the agreement, in every copy), and the object travels with it, with
its nonce, so any reader of a copy recomputes the commitment
and checks the signature.

Both are one-way doors: readers refuse what they do not know. For the journal route only the reader of a copy that carries one updates
first, the other side included if opening it to them is approved; for the deal-book member both sides and the adjudicator do. A copy without the object never says "signed by them":
it shows `basis`, `checked` and `tie` as the holder's statement, or nothing.

A signed object, named or not, whose key or domain is a party's, or bound to a party's operator, is shown as "not
independent", as a referee is (`I/deal_v1_independence.go`). It is shown, never dropped.

**What a signed object is.** The signer's own JWS or COSE object unchanged (for email, what DKIM signed), never a company
format. Its key comes by one of three routes: the agreement pins it; the agreement names a web address, whose key file is read and
sealed when the deal is agreed; or it is in a directory the reader trusts. A role named in a sharing term (#3416) is
recognised by the same routes. A key the object itself points at shows only unaltered bytes.
The email's signature is checked and sealed when the email arrives, since those keys are replaced.
The profile text of this member goes to Steven at its exact head.

Each kind of signed object is declared with what its signature covers. Two more to declare: a signed HTTP message
([RFC 9421](https://www.rfc-editor.org/rfc/rfc9421): the components it lists; a body only where `Content-Digest` is
covered and the reader recomputes it from the body) and
[Poppy's](https://github.com/action-state-group/agent-action-capsule/issues/1183) Session token (which agent made which
request; the operation and the approval are unsigned, so they are only held).

**Tying a message to a payment.** Only what the signature covers is read: for email, the signed headers and the signed
body (DKIM need not sign `Subject`, and may sign only part of a body; an amount found outside the signed bytes is not
the sender's). What must match depends on the object: a payment or refund statement, its reference, amount and currency;
a carrier's event, the tracking number and what happened; an AP2 Payment Receipt, the mandate it names by hash, with the
amount read from that mandate. With no match in the deal, or two, it is "not matched". Naming the exact record a message answers would need
[#3565](https://github.com/action-state-group/actionstate/issues/3565); this note does not design it.

**An email's dates.** The date inside the signed part is the sender's statement (the bank's, for a bank's email); the date
the holder added it is the holder's word; neither is proven without a witness.

**What each source does not show.** DKIM: this domain signed these fields; not that money moved, nor that they are still
true. API answer: what the holder says it was told. Signed object: the key holder said it; not that it is so.

**Repeats and changes.** The holder checks the signature first, then drops repeats: by the passing signature aligned
with the sender (one record however many signatures a message has), and where none passes, by the digest of the bytes.
So a signed email under other transport headers seals nothing new (an unsigned one does, and both are only kept), and an edited copy that keeps the old signature fails
the check and is recorded as failed, not dropped. Forwarded as an attachment: the original bytes survive and still
check. Forwarded inline: the signature is lost, so it is "the holder's record only". Unsigned fields can be
edited without failing, which is why they are not read. Old, or about another payment: where amount or reference
differ, it is "not matched". Key rotated: the key captured at sealing still verifies; if it was already gone when first
seen, the page says "cannot be checked".

A later reader, offline, learns that the signature matches the key the holder disclosed. That the domain published that
key (`key_source: dns`) is the holder's word, unless the reader still finds it in DNS.

## 5. One case: a $45 card refund

1. The row is "refund of $45.00". The shop's processor is `pay.example`.
2. The processor emails the buyer: refund of $45.00, reference R-81. The buyer's agent seals it: the signature passes and
   matches the From domain; amount and R-81 in the signed body match this row and the seller's refund leg. The row shows:
   "pay.example's email, sender's signature checked; matched by reference, amount and currency; the same message could
   also be shown on another deal." The row's status does not change.
3. The email is forwarded to the buyer's other address and noted again. Attached: same signature, nothing new is
   sealed. Inline: a second record, "the holder's record only"; it adds nothing.
4. It arrives twice from the processor: same signature, nothing new is sealed.
5. Dispute: the buyer chooses to open the email to the adjudicator, so that copy (and none for the shop) carries the journal record and its opening; the adjudicator recomputes the commitment and re-checks DKIM against them, offline. It reads: the
   signature matches the key the buyer disclosed for the processor's domain (that the domain published it is the
   buyer's word, unless DNS still shows it). It does not read: the money reached the card. The adjudicator weighs it;
   for the bank's own word they need another message, today again an email.
6. Had the processor signed its own statement of the refund over the agreement digest, the row would read
   "pay.example signed; signed over this agreement". The status still does not change by itself.

## 6. Two more cases, and the other users of this record

**The carrier saw the complaint (ruled; the journal route).** The buyer's claim is a deal record. A carrier signs "saw this record" over
its digest ("signed by them; signed over this deal"). It carries the carrier's own signed time, shown as the carrier's
statement: the carrier says it held the record then, not that anyone read it. Its first use is this: proof that the complaint was with the carrier at that time, and no more (not that it
reached the shop). With only a delivery email, it reads as that
email, checked or not.

**The provider's mandate (ruled).** A reader may rely on the person's own signature, or on a mandate from a provider or
wallet the agreement names. The page always says which: "your agent recorded your yes", "approved through {provider}" or
"approved with your own key". "Approved through {provider}" always carries its tie beside it: "matched to this deal by
its checkout", and the other-deal sentence where it is matched by number only. The person's signature still reads as missing until it is there. Each side's mandate is
sealed by that side, on the route its contents allow (section 4); a copy that carries none reads "no mandate from this
side", never a failed check. An AP2 mandate signs a checkout, not our agreement, and two agreements can cite one checkout: it is never "signed over
this deal", only matched, by the checkout's digest where a record of this deal carries it and by its number otherwise.
The adapter reads a plain JWS mandate and not yet the selective-disclosure (SD-JWT) form (`examples/ard/ucp/ap2.py:7-9`).
A mandate's other fields are not designed here.

**What a mandate reveals across sellers.** The provider's name and key are shared by all its users and tie nobody on
their own. A subject or account identifier, the person's or agent's own key (`kid`, or a key binding), a payment
instrument, or a mandate reused at two sellers would each tie a person across sellers. So a mandate travels in ordinary
copies (the deal-book route) only if it carries none of these: a fresh key for the conversation, no stable subject, one
mandate per deal. Otherwise it is private: the journal route, opened only when the person chooses, to a named reader, and
other copies show nothing of it. Today's mandate forms were not designed for this; a reader cannot assume it.

This design governs our record and copies, not what the payment rail gives the seller: on AP2 the merchant receives the
mandate at checkout.

A standing permission (ruled) shows the seller's side, before the agreement, at most that this seller and these items
are allowed, never an amount range or a budget; after it, only what the payment rail requires. A mandate held as a signed
input follows the same rule when it is opened to the other side.

**A carrier's event (#3408)** is this record with `role: carrier`; its format is the carrier's own, not designed here.
Until a carrier signs, its email is `basis: email`. **A party that signs but keeps no book** (#3407) is the "signed by
them" case. No link between deals is added.

## 7. Order of work

1. Email and other private words on v1: words that do not say "merchant", one seal per message, the journal overlay
   and `book.attachments` on a copy the holder's yes opens; differences read amounts from the signed parts only (today's email
   differences can read outside them). Its readers ship first.
2. The agreement's optional `outside` list (`{role, row, key | domain}`), which adds only the third point, and signed
   objects (the deal-book `outside` member for carrier events and mandates with nothing private, then AP2 receipts for
   payments). The list is profile text too: it goes to Steven at
   its exact head.
3. API answers, one rail at a time.

## 8. Decided in this note, and Steven's answer

Decided here: a third party's word is kept whether or not the agreement names it, and a buyer's own bank is never
required to be named (naming it tells the seller who it is); no format of ours is asked of a third party, their own
signed object and their ordinary email are taken as they are.

Steven approved two principles on 26 December 2026 at 18:48 US Central (Buzz event
`2194efc9949bd1a3f18e292b5f9139e47cf3853523900059366fbd0d6b0b577d`): "yes new format, no hold, yes referee, size
postgres, buyer too, post pack. yes 3567 3546 3563". The question put to him as "yes 3563" read: "what an outside party
says about a deal, such as a bank or a carrier, is shown with its name, but never changes the deal's status by itself.
Private words go only into the dispute copy." The two items below give that answer and, after it, this note's design
for it, which he was not asked about.

1. **An outside word is shown with its name and never moves the status by itself** (approved). Design: the dispute
   readiness answer (#3465, the one computed reader that could use it) lists such a word as a document held, with its
   three points, and no line turns to ready on it alone.
2. **Private words go only into the dispute copy** (approved). Design: a private word stays in the holder's journal
   and is opened only on the holder's yes, to a named reader. Closed by default, so the other side learns nothing before
   the holder chooses: a buyer who seals their bank's email does not show the shop they went to their bank. It is a
   profile change beside the ruling that keeps the person's `words` to their own copy. The alternative, a commitment in
   the deal book, would tell the other side at once; it stays only for signed objects with nothing private. **Open:**
   opening a private word to the other side before a dispute is not approved (Steven was asked on 26 December: "as noted"
   or "dispute only"), and the profile as merged (section 10, rule 11, #3615) lets only a decider read the dispute copy,
   so it would be a later profile change.
