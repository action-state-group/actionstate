# The holder's own words, opened on the own copy and line by line on share (#3405)

Status: design note, before code. Nothing here changes code or a spec.

Sources: [the item](https://github.com/action-state-group/actionstate/issues/3405), its
[sizing](https://github.com/action-state-group/actionstate/issues/3405#issuecomment-8079976776) and
[Sherlock's answers](https://github.com/action-state-group/actionstate/issues/3405#issuecomment-8080001486) and the
[review of this note](https://github.com/action-state-group/actionstate/pull/3409#issuecomment-8080211411).
Code read at `3ab295611`. `P` is `deal/go/dealprofile/x-deal-v1/PROFILE.md`, `I/` is
`deal/go/internal/deal/`, `X/` is `deal/go/dealprofile/xdealv1/`.

## 1. Why new records are needed

- The request's commitment sits in the intent beside `max_total_minor` and `allowed` in the clear
  (`I/deal_profile.go:627-665`). The digest covers the whole record (`P:77`), so the words cannot
  be tied to the deal without handing over the limits.
- No shared record cites an approval, and a journal record is never sent (`P:115`).
- The words are openable already: each has its own nonce, and `sha256-jcs-nonce256` is a
  registered mechanism (`spec/verification-display-v0.md` 7.1, 7.2). That spec does not change.

## 2. The person's yes (read this first)

An agent that runs `capsulectl` can pass any flag and type at any terminal it opens. `--said` is
such a flag (`I/deal.go:2215`), every record is signed by the agent's record key, and no person's
signature is produced today (`P:637`). So **no check inside the tool stops an agent from setting
the yes alone**.

| | How the yes is given | Meets "an agent cannot set it alone" |
|---|---|---|
| A | A confirmation surface outside the agent's control, holding the person's key: it displays the reader and the exact text itself and signs what it displayed: the `deal_id`, the reader, the digest of every record it opens (words records and, for a bank, the check-result record) and its text, and a one-time value | Yes |
| B | The host's own confirmation prompt, recorded by the agent as the person's yes | No: the reader and the holder rely on the host |

A key that only needs the person's presence (a plain passkey prompt) is not enough: the agent would
choose the digest and describe it. **Decided: B now, A later.** The requirement asks for "the person's yes" and leaves the person's own
signature (agent-action-capsule#627) out of this item, so B meets it on one condition: every page
and prompt says "your agent recorded your yes", never "you approved this opening". This is the
standing every approval has today. A stays the target, as its own item with #627. The opening record
takes A's signature later without a new record kind: beside the record, as section 8 of the profile
has a person's signature over an approval. Steven is told of the limit; holding part b for A is
Steven's call. Part a (own copy) needs neither.

## 3. Settled

**The words record.** One per request, per answer given in words, and per message the holder's side
sent. Members: `of` (`request`, `approval`, `message` or `limit`) and `words_commitment`, with
the block's `deal_id` and `at`; an approval's also has the approval's `choice` and `proceed` and
`check`, the digest of the check record it answers, which is what an act cites (`P:607-613`); a
`confirm_limits` approval has no check and has `intent`, that intent's digest, instead. No counterparty fingerprints, amounts or clear limits. It is sealed twice, as an offer is (`P:543-548`): in the
journal, and as a standalone Capsule signed by the holder's record key, which is what travels.
Reason: a journal inclusion proof would tell the reader the size of a journal log of the holder's.

**Same words.** The words record commits with the **same nonce and text** as the intent's
`verbatim_commitment` (or the approval's `said_commitment`: the nonce of that commitment member, not the record's), so the two commitments are equal. The
profile states that equal commitments mean equal text here, which section 7.2 of the display spec
permits only when stated. The holder's verifier requires equality; a referee later handed the
intent compares the two strings. A later change of the request is a new intent and a new words
record.

**What the reader may conclude.** "This side recorded saying this", with whose key sealed it, at a
time this side states: nothing in the copy shows when. The travelling Capsule is in no log, so a
reader cannot tell a record sealed at the time from one sealed at share time (see the pin, below).
Nothing about limits, and nothing about what the intent allows.

**No words, no line.** An `agent_card` answer gets no words record. The holder's own copy draws
"answered without words".

**Old deals.** No words record is sealed afterwards, so part b offers nothing for them.

**The opening record** is a journal record, not the existing share record. Sherlock's two
conditions are that it is sealed by the holder's record key in a log that cannot be rewritten
unseen, and that the holder's own copy can show it. The share record is kept in a local table and
its bare digest is appended to the disclosure log under that log's signed checkpoint (`I/deal_share.go:1940-1975`), is not a Capsule the record key signed, and is in
no copy. The new record holds the reader's name, the digest of every record opened (words and check-result), the file's SHA-256 and
the person's yes. It is appended before the file is written.

**Own copy (part a).** For a new deal it uses the words records' signed Capsules. For an old deal it
carries journal records with their inclusion proofs under the journal's signed checkpoint. An
inclusion proof does not say which deal a record is of, so the record itself or something sealed
must. Every approval but `confirm_limits` carries `deal_id` (`X/check.go:415-425`), so each answer,
refusals included, opens on its proof. An intent and a `confirm_limits` approval carry none
(`P:91-94`): the intent is tied by the agreement's `intent` ref, and a `confirm_limits` approval by
that cited intent. An intent sealed after the agreement (`I/deal_v1_agree.go:104-108`) is not tied,
and reads "recorded after the agreement, so it cannot be tied to this deal". The first PR proves with
a test that a journal bundle can carry such a record before anything else is built.

**Names.** A shared copy with opened lines carries `book.opened`, an object `{records, lines, journal?}`:
`records` is a list of `{pair, nonce, text}` (a check-result record has its pair only) and `lines`
is section 5's list, and `journal`, present only on an old deal's bank copy (section 6), is a
list of `{record, inclusion, openings}`, each naming the journal checkpoint it is under: a journal
split by window is several logs (`P:617-619`). It is absent, never empty, when no line is chosen. `report/go/receipts.go`
refuses a nested receipt that carries it, as it refuses `opening`.

**Byte for byte (requirement 9).** The bundle and the report of a shared copy with no line chosen
equal those made before the change. Tests: the `testdata/deal-v1` vectors stay unchanged in Go,
Rust and Python, and a command-level test compares both files with a fixed nonce and clock. The
`--html` page is not compared.

## 4. One-way doors

| Door | Reversible while | What would reverse it later |
|---|---|---|
| The words record's and the check-result record's members, and the equal-nonce rule | no released `capsulectl` has sealed one | only a second record kind beside it; readers keep reading the first for ever |
| `book.opened` and the own copy's new member | no released `capsulectl` has written one | a new member name; a reader from before refuses a copy with a member it does not know, and reads a copy without one |

Messages received from the other side are out of this item. `of: message` can later carry who a
message came from without a second record kind: an optional `from` member, absent meaning this
side's own. Records are closed, so a reader from before refuses a record that carries it.

## 5. One scenario: a buyer opens one approval line to the seller

1. The buyer's agent asks the buyer for a request within a $50 limit. The intent is sealed as
   today. A words record `of: request` is sealed with the intent's nonce, journal and signed pair.
2. The check pauses; the buyer says "yes, buy the blue one". The approval is sealed as today. A
   words record `of: approval`, `choice` and `proceed` as the approval has them, is sealed with the nonce of the approval's
   `said_commitment`.
3. After the purchase the buyer picks that one line for the seller. The tool prints the exact text
   and the reader's name and asks for the yes (section 2).
4. Checks before writing: the agent records the person's yes for that text and reader (B: nothing
   verifies it was the person's); the words record's commitment equals the approval's; the share gate runs over the opened text as well as the copy and refuses a
   private value.
5. Files written: the counterparty bundle, today's content plus `book.opened` with that one pair and
   its `{nonce, text}`; in the journal the opening record; in the disclosure log the share record,
   as today.
6. The seller's verifier (Go, Rust, Python or the receipt module) verifies the bundle as today,
   then for the opened line: the pair's Capsule and signature; the signer is the key of the
   holder's side in this deal; `deal_id` matches; the commitment recomputes from `{nonce, text}`.
   Any failure refuses the copy.
7. The page draws the line, marked as what the buyer's side recorded saying, and every other line
   in `book.opened`'s list of lines as "not opened to you". The bundle holds no intent, no limit
   and no other text.

`lines` holds one `{of, record, check?}` for every words record of the deal, in journal order,
where `record` is that record's digest, so two messages or two answers to one check stay apart and
an opened pair is matched to its place. It holds no text, commitment or answer. It tells the reader
how many messages and answers exist. It is the holder's own list at share time, and nothing stops
the holder leaving one out. A reader cannot check it: the pin below shows only that an opened record
was sealed by the agreement, since its other entries are opaque and nothing after the agreement is
in it.

A copy with nothing opened has no `book.opened` (byte for byte today's), so its page cannot tell an
old deal, a wordless answer and an unopened line apart. On it the request, and an approval for each
act that cites a check, read "this side's words are not in this file". "Not opened to you" is used
only where `lines` lists the line.

## 6. #3406 part 1 and the sealed contact

**The bank copy is another case** ([#3406](https://github.com/action-state-group/actionstate/issues/3406)
part 1) and loosens nothing above.

- **A new audience**, a named outside reader, beside keep, counterparty, adjudicator and audit
  (`deal/go/dealprofile/names.go:108-116`). One-way door: once a release writes it, readers keep
  accepting it.
- **What it opens**, each on the person's yes for that reader: the request, the approval (its words
  record above) and the check made before paying. The verdict cannot travel: its `rules` findings
  carry `limit` and `value` (`I/deal_profile.go:1298-1302`, `:556-580`). Instead a second new
  record, sealed with each verdict and signed the same way, holds the check record's digest,
  `result` and the differences as question, rule and field; the approval's words record names the
  same digest, and so does the act. The
  payment's amount is read from the deal book's own payment record. The share gate refuses a card
  number or home address in any opened text.
- **The limit is its own committed record** (`of: limit`, the limit as text), opened only as its
  own line with its own yes. It commits to the text the person was shown, not to the intent's
  numbers.
- **Old deals.** There is no words record, so the request travels only as the whole intent, limit
  included: it needs both yeses, the screen says the limit goes with it, and the reader's page still
  draws the limit as its own line. It travels in `book.opened.journal`, as `{record, inclusion,
  openings}`: the intent record as the journal holds it, its inclusion proof under the journal's
  signed checkpoint, and the `{nonce, text}` of `verbatim_commitment` (`P:504`), tied to the deal by
  the agreement's `intent` ref. The reader checks the proof, that the agreement cites this record's
  digest, and that the commitment recomputes. An intent the agreement does not cite cannot travel. The proof tells that reader the size of the
  journal log it is under (on a journal split by window, that window's), and the consent screen says
  so. **An old deal's approval and check result** travel
  the same way, as whole journal records: the approval, the verdict it approves and the check the
  verdict answers, which is what a payment cites (`P:115-118`, `:607-614`), each with its inclusion
  proof, and, for an answer given in words, the `said_commitment` opening. An `agent_card` answer has none
  (`I/deal_profile.go:1359-1363`) and reads "answered without words". They disclose more than the line: new and previous limits
  and the options shown (`I/deal_profile.go:524-540`, `:1356-1369`), and the rules' `limit` and
  `value` in the verdict. So they need the limit's yes too, and the consent screen lists each of
  these values before it. The reader's page draws any limit as its own line. **Open** (section 7).

**The sealed contact** (#3406 part 4, [ruled](https://github.com/action-state-group/actionstate/issues/3406#issuecomment-8080069552)).
The contact is committed with `sha256-jcs-nonce256` in the offer or agreement, for a business too,
so the signed offer stays in an audit copy. The seller's side sends the buyer the opening no later
than the agreement; a bare offer need not carry it. Its `{nonce, text}` is the opening shape of
section 5: a business's travels on every copy where an opening may, a private seller's only to the
buyer and to a named reader on their yes. A buyer's copy of an agreed deal with none reads "the
seller's contact was not sent".

## The pin at agreement

Today the stamp proof the other side holds is of the sender's deal book
(`deal/go/open.go:480`). Its shelf checkpoint also covers the journal's facts, but only as hidden
values that are proved to nobody (capsule-evidence `store/shelf_stamp_proof.go:129,178`,
`go/v0.13.1`), so it gives no count or order for a deal. The deal book fixes only the journal
records it cites: the offer, the admission decision, the intent and each act's check. So an opened
message or answer is checked against nothing the other side held at the time.

A yes adds an optional `journal_pin: {count, digest}` on `agree` (kind `agreement`). For each of
this deal's journal records so far, in journal order, the holder draws a nonce and takes
SHA-256(JCS({nonce, record digest})); `digest` is SHA-256 of the JCS array of those values. A bare
digest is not enough: a disclosed digest needs a record with an unguessable member (`P:423-430`),
and not every journal record has one (`I/deal_profile.go:1017-1023`). An opened line then travels
with the array and its own entry's nonce; the reader checks the array against the pin and finds the
entry. That shows the record was in the list sealed at agreement, at that place. It does not show
that the list was complete, or anything about the journal afterwards; later records would need later
pins. It tells every reader of the agreement the count of all the deal's journal records, checks and
verdicts included. It is a one-way door: an older reader
refuses the agreement, and no deal made before it can gain a pin. A no changes nothing else here,
and the page then says the line is this side's own record.
[Answer in full](https://github.com/action-state-group/actionstate/issues/3405#issuecomment-8080164737).

## 7. Open

**The pin question** ([Sherlock](https://github.com/action-state-group/actionstate/issues/3405#issuecomment-8080114731)):
does the stamp proof each side sends at agreement pin that side's journal records too? From the
code, no: it fixes the deal book, not the journal's count or order (the section above, which also
gives the `journal_pin` a yes would add). **Steven decides "yes pin".** Either answer builds: a no
changes nothing else here.

**The old-deal bank copy** (section 6): it meets #3406 part 1 only by disclosing whole records, so
the limits, the options shown and the rules' values go with the request and approval, on the limit's
yes. Is that acceptable, or should an old deal offer the request alone?

**If "three kinds of line" is ruled** ([proposal](https://github.com/action-state-group/actionstate/issues/3410),
not ruled, not sized here). *Stays:* the words record for the person's request and approvals, the
`{nonce, text}` opening and `book.opened`, since those lines still never cross. *Changes:* a message
that crosses would be a record the sender signs and sends, so `of: message` would cover only what
stays private, and messages received need no `from` on a words record. `journal_pin` would be needed
at settlement as well as at agreement. As drawn above it would not be enough for unopened lines to
show as unopened: a reader cannot match `lines`' record digests to salted entries without each
entry's nonce, and two pins drawn separately do not show that the later one kept the earlier. The
pin would need the same nonce per entry in both, the earlier array as the later one's prefix, a
nonce revealed for every listed line, and each entry's kind.
*Unnecessary:* nothing built by pull requests 1 and 2; in 3 and 4, only the
words record for a message that crosses. The mandate is a new signed statement and uses none of
this. So `journal_pin`'s
entry shape is the one choice to hold until the ruling.

## 8. Pull requests

1. Own copy: profile text, verifiers in Go, Rust and Python, vectors. 2. Own copy on the page.
3. The words record, sealed at intent, approval and message. 4. Opening on share, with the yes and
the opening record. 5. The reader's page. 4 stacks on 1 and 3; 5 on 2 and 4. Each profile change
needs Steven's approval at its exact head.
#3406 part 1 follows 3 and 4; the sealed contact follows 4. The first profile PR of #3406 (parts
2, 3 and 5) does not wait for this note.
