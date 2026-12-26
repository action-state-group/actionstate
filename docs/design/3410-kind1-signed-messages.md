# Every crossed message signed by its sender, and the pin at agreement (actionstate#3410)

Status: design note, before code. Nothing here changes code or a spec.

Sources: [the ruling](https://github.com/action-state-group/actionstate/issues/3410) (section "Ruled"),
the [sizing](https://github.com/action-state-group/actionstate/issues/3410#issuecomment-8081129590), Sherlock's
[acceptance line](https://github.com/action-state-group/actionstate/issues/3410#issuecomment-8081176444) and Steven's
"yes pin root" with its four conditions (buzz event `4ffa1710`). Code read at `3bd46f6a4`. `P` is
`deal/go/dealprofile/x-deal-v1/PROFILE.md`, `I/` is `deal/go/internal/deal/`.

## 1. Today

A message is a journal record of the side that noted it: `from`, a commitment to the text,
`sent_at`, channel and counterparty fingerprints (`I/deal_profile.go:958-970`, `P:123`). Only an
offer, a decline, a cancellation and deal-book records reach the other side (`P:543-548`). So "what
they told us" is our word.

## 2. The sent message

A fourth record sent whole, sealed as the other three are: a journal record, and a standalone
Capsule signed by the sender's record key.

| Member | Content |
|---|---|
| `conversation` | 64 hex characters, drawn by the first sender; every later message carries it |
| `previous` | the record digest of this sender's previous message in the conversation, or `null` |
| `seen` | the record digest of the last message held from the other side, or `null` |
| `to` | the recipient's record key, as an offer's `to` (`P:173`), so a message cannot be carried into another exchange |
| `content_commitment` | `sha256-jcs-nonce256` over the text |

`deal_id` is present once an offer exists and absent before. The standalone Capsule's `action_id` is
`"<conversation>/sent"`, since there may be no `deal_id` (today it is `"<deal_id>/sent"`,
`deal/go/send.go:134`, `deal/go/dealprofile/xdealv1/sent.go:152-153`); PR 1 adds that rule. The text travels beside the signed
pair as its `{nonce, text}` opening, so no words sit in a digest-committed field
(`spec/verification-display-v0.md` 7.1). A sender with no previous message and nothing received
writes `null` for both.

**Before signing, everything that goes out passes the share gate:** a message's text, and every
offer, decline, cancellation, agreement and deal-book record the agent sends. Today the gate runs
over a copy before it is written (`I/deal_v1_merchant_order.go:156-168`); this adds the outgoing
records. A signed record cannot be cut, so the gate refuses and nothing is rewritten. It knows the
holder's private values and cannot judge anything else in a text.

## 3. What the offer and the agreement cite

Every offer of a release that sends messages carries `conversation`: the one its messages before it
used, or a new one drawn for it. Every later message of the deal uses it. Every offer and agreement carries
`messages: {sent, seen}`: its author's last sent message and the last one held from the other side,
each a record digest or `null`. Both heads are cited because messages can cross: if each side sent
while the other's message was in flight, one head does not reach the other side's latest. Since
every message names its sender's previous one and the last one it had seen, the two heads reach
every message the author holds.

The ruling says each offer and agreement "names the last crossed message its author holds"; this
is that, with both ends of a crossing. A deal with no signed message carries no `messages`; its offer's
`conversation` is then unused. (Its agreements still carry `journal_pin`, section 6.)

## 4. What a reader concludes

First, each link is checked: it names a message of the same conversation; `previous` and
`messages.sent` one of the same signer as the record that carries them, `seen` and `messages.seen`
one of the other signer. A link that fails refuses the copy.

| Case | Reads |
|---|---|
| A message the other side **names directly**, in a `seen` or a head | "sent by one side and received by the other" |
| A message only reached through its own sender's later `previous` links | "sent; nothing here shows the other side received it" |
| A digest named by `previous`, `seen` or a head, with no such message in the copy | "a message named here is not in this file" |
| Two messages by one key with the same `previous` | the sender signed two different next messages; both are shown, marked so |
| The two agreements' heads reach different sets | both are true of their authors; the lines only one side holds are marked |

A link to a later message does not show an earlier one arrived, so only a direct name counts as
received. No case reads that the conversation is complete. The page says: "Only messages sent
through this tool are here." A message one side noted and never received signed stays that side's
note.

**Before the first act.** The ruling wants both sides to have signed the same conversation, so the
first-act gate (`P:670-677`) also refuses unless both agreements' heads reach the same set of
messages, the holder holds all of them, and no message has two different next messages. An
agreement is sealed once, so a message in flight at signing leaves the deal unable to act: that
deal stays in the book as agreed, with no act, and the sides make a new offer in the same
conversation. No cancellation of an agreed deal is added (today's cancellation withdraws an offer
before the deal starts, `deal/go/open.go:82-85`). To make that rare, the tool
sends no message of a conversation between signing and receiving the other side's agreement. With a
counterparty that runs no layer this check, like the rest of the gate, does not apply.

## 5. Receiving

The receiver checks the Capsule and signature; that `to` is its own record key; that the signer is
the key it already knows for the counterparty on this deal or conversation (the first message fixes
it); and that the commitment recomputes from the opening. A message with `to: null` (the sender
knew no key, as with an offer to a counterparty with no layer) is bound to no recipient, and a page
says so. A message already held is stored once. A gap is kept as a gap. Retention follows shelf-forms §6.6:
nothing of a matter is deleted before it is settled, and a deleted record leaves a tombstone, so the
page reads "deleted", not "missing". Bounds are the receiver's settings. With a counterparty that
runs no layer, we hold what we signed and what we noted.

**Who gets the texts.** The two sides already hold them, so a keep copy and a counterparty copy
carry each message with its `{nonce, text}`. No other reader (an adjudicator, an audit, a bank)
gets a message or its opening without the person's yes for that reader, message by message, by
#3405's mechanism; A signed message record holds no text, only its commitment and links, so
two things travel apart: the pair, and its `{nonce, text}`. A message opened to such a reader goes
with its opening, and the pairs on the link path from the offer and agreement heads to it go
**without** openings. The yes says so: the reader learns everything those records hold but the
words: how many messages lie on that path, their order and links, who signed each and to which key,
the conversation id, which earlier deal of that conversation each belongs to (`deal_id`), and each
record's other members. The yes names these. With nothing opened the copy carries no pair. #3405 opens a line only if its
signer is the holder and its `deal_id` is the deal's (its note, section 5), so messages need their
own check: the signer is the holder, or the `counterparty_key` of the deal's agreement; and the
record's `conversation` is the one the deal's offer carries. It also belongs to this deal only if its `deal_id` is this deal's, or
it is reached through `previous` and `seen` links from the heads of this deal's offer and
agreements: a message before this offer, or under an earlier one. A later deal's message in the same
conversation is reached by neither and refuses the copy.

## 6. The pin at agreement ("yes pin root")

It rides in the same profile change as `messages` on the agreement: one head.

**Member.** `journal_pin: {root}` on `agree` (kind `agreement`). No count.

**The set**: every record of this deal's journal (`DealJournal`, which includes
the records local steps bind that carry no `deal_id`: the intent, a `confirm_limits` approval)
sealed before the agreement, **except the journal copy of any record that crosses** (offers,
declines, cancellations, sent messages). Crossed messages are fixed by their own chain. The
binding of a record with no `deal_id` to this deal is the holder's own.

**The root.** Each leaf is SHA-256(JCS({nonce, record digest})), one fresh nonce per record. The
set is padded with random leaves to the next multiple of 4096 (at least 4096), and within each block
the real and random leaves are placed in **random order**, so an inclusion proof's leaf index says
nothing about how many records there are. `root` is the Checkpointed Local Log root over the
leaves. A root and a proof then show at most how many blocks of 4096 the set has. An opened line
travels with its nonce and inclusion proof.

**What a reader sees beside an opened line.** With a pin that checks: the record was in the set its
holder sealed at this agreement; that it belongs to this deal is the holder's statement. With no pin
on the agreement (a deal from before, or a side that wrote none): "no pin; a line opened later
cannot be shown to have existed at agreement".

**A settlement pin, later and not ruled here.** Padding and "the later pin extends the earlier" do
not pull against each other if each step is padded: the settlement pin is the root of the same log
after further blocks of 4096 (the records sealed since, padded and shuffled in the same way). A CLL
consistency proof between the two shows the earlier blocks unchanged and no count. CLL's sizes are
node counts, not leaf counts (4096 leaves make a size of 8191, 8192 leaves 16383;
`mmr/tree.go` of `checkpointed-local-log/go@v0.12.0`), so the proof is between those sizes. The member
would be a new one on a later deal-book record, and nothing in this change needs to move for it.
What this change must fix for ever is the block size and the leaf form.

**What no page or doc says:** that the set was complete. It shows that an opened record was in the
set sealed at agreement. It shows nothing sealed afterwards, and does not answer a side that opens
only the favourable lines.

## 7. One-way doors

| Door | Reversible while | Later |
|---|---|---|
| The sent message's members | no release has sealed one | readers keep accepting it for ever |
| `messages` on offer and agreement, `conversation` on the offer | no release has sealed one | a reader from before refuses a record that carries them |
| The bundle member that carries messages and their openings | no release has written one | a new member name; a reader from before refuses the copy |
| `journal_pin`: leaf form, block size 4096, padding and random order | no release has sealed one | a second member beside it, never a change to it |

## 8. Noted messages, and `of: message` in #3405

With signed messages a crossed message needs no words record: both sides hold its text. Against a
counterparty with no layer, though, everything it said is only our note, and the page for the other
side must show what we saw from it. A note is a journal record that is never sent (`P:123`), and a
shared copy may show words only when a sealed record it carries commits them
(`spec/verification-display-v0.md` 7.1). So `of: message` stays, **for noted messages only**:

- A words record (#3405's note, section 3) with `of: message` and `from` (`self` or
  `counterparty`), sealed beside each noted message, committing the text with the note's own
  `content_commitment` nonce, so the two commitments are equal.
- A shared copy opens it as #3405 opens any line: chosen by the person, with their yes for that
  reader, as the pair and `{nonce, text}` in `book.opened`.
- The page reads "noted by <side> as received from the other side" (or "as sent"), never as that
  party's words. Its time is the noting side's clock.
- A note sealed before this ships has no words record and is not opened.

Steven holds this member (#3405 pull request 3); it is confirmed at the head, not dropped.

## 9. Pull requests

1. Profile text, schema, checks in Go, Rust and Python, vectors: the sent message, `messages`,
`conversation`, `journal_pin`. 2. Sending and receiving, with the gate. 3. Offer and agreement cite
the heads; the pin is computed. 4. Messages in a copy, and the verifiers. 5. The page. 2 and 3
stack on 1, 4 on 2, 5 on 4. PRs 1, 3 and 4 need Steven's approval at the exact head.

A deal with no signed message carries no `messages`. Its offer still carries `conversation`, and
every agreement a releasing side writes carries `journal_pin`, so both records differ from today's
with or without messages.

## 10. Settled

[Sherlock's answers](https://github.com/action-state-group/actionstate/pull/3415#issuecomment-8081479911):
both heads; pad to the next multiple of 4096 rather than writing no pin; records with no `deal_id`
are in the set on the holder's binding; `of: message` stays for noted messages (section 8).

**For Sherlock to see:** section 4's first-act rule is the ruling read strictly: a message crossing
the agreements stops the deal until a new offer. Showing the difference to the person and letting
the act go ahead would be looser than the ruling.
