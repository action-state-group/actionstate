# Disclosure pack profile v0 (`disclosure-pack/0`)

Status: draft v0. This profile fixes the `policy` member of the signed
`disclosure-policy/0` file that a holder's evidence commitment pins. The member's
structure is [`schemas/disclosure-pack.schema.json`](../schemas/disclosure-pack.schema.json);
shared vectors are in [`testdata/disclosure-pack/`](../testdata/disclosure-pack/).
The key words MUST, MUST NOT and MAY are to be read as in RFC 2119.

This version defines the document, the vectors and the check. No reader or
responder in this repository applies it yet.

## 1. The document

The envelope stays `disclosure-policy/0`: `{profile, key_id, policy, sig}`, with
`sig` an Ed25519 signature over the JCS (RFC 8785) form of the object without
`sig`. The whole member MUST have a JCS form, so every integer in it, `settings`
included, is within ±(2^53−1). A commitment names the file by `lcap.policy_uri` and
`lcap.policy_digest`. Nothing is added to the commitment or to the evidence
request manifest, which carries no digest.

A `policy` member that follows this profile has `"profile": "disclosure-pack/0"`.
A member without it is one of the earlier shapes and is read as before (§8).

A person's default:

```json
{
  "profile": "disclosure-pack/0",
  "baseline": "disclosure-baseline@1",
  "private": ["amounts", "counterparty_identities", "exact_timestamps", "free_text",
              "other_customers", "payload_content", "reasoning",
              "name", "contact", "asked_of_you_log", "shop_purchases", "pre_book_history"],
  "tiers": {
    "stranger":       {"answers": ["checkpoints", "checkpoint_range", "history_card/1", "history_card/2"],
                       "budget": {"asks": 3, "per": "P7D", "shared": true, "placeholder": true}},
    "identified":     {"answers": ["standard_history/5"],
                       "budget": {"asks": null, "per": "P7D", "placeholder": true}},
    "counterparty":   {"answers": ["record", "exchange", "correlation", "deal_half", "adjudication"],
                       "budget": {"asks": null, "per": "P7D", "placeholder": true}},
    "under_contract": {"answers": []}
  },
  "judged": [],
  "max_request_bytes": 65536
}
```

**Holder settings that are not disclosure** MAY go in a `settings` object of the
member. The profile does not interpret it and a checker ignores it, but it is
inside the member, so the policy digest covers it.

### 1.1 Two digests

- The **file digest** is `lcap.policy_digest`: the SHA-256 of the signed file's
  bytes. A new signature, key or serialization changes it.
- The **policy digest** is the SHA-256 of the JCS form of the `policy` member. It
  changes only when the member says something different.

A reader that holds the file recomputes the policy digest from the member.

## 2. Private classes

`disclosure-baseline@1`'s private list is `payload_content`, `amounts`,
`counterparty_identities`, `free_text`, `reasoning`, `other_customers` and
`exact_timestamps`. A member's `private` MUST contain all seven and MAY add more.
A holder narrows only by adding a class or by answering less within a tier. No
member, request, catalog entry, contract or pack removes a class.

A person's default also lists `name`, `contact`, `asked_of_you_log`,
`shop_purchases` and `pre_book_history`.

### 2.1 Entitled parties

A private class is disclosed only to the party entitled to it. This table is part
of the profile: no member, tier or request adds a row.

| Class | Entitled party |
|---|---|
| `amounts`, `exact_timestamps`, `payload_content`, `free_text` of one deal | the counterparty of that deal, for that deal only |
| `counterparty_identities`: the counterparty's own identity, never another's | that counterparty |
| `amounts`, `exact_timestamps`, `payload_content`, `free_text` of one deal's records, the identities of that deal's two parties, and the referee material | the adjudicator the deal names |
| `amounts` and `exact_timestamps` of the holder's own payment legs: side, amount sent or received with the receive fee, routing fee, payment reference, status, observed time and the terms leg paid; never a preimage, never the counterparty's legs | a countersigner the holder engages, after the countersign sign-up step has said so before the holder agreed, and while the countersigner's directory row says the same |
| `payload_content` of a `declared_count` record | a countersigner, only when the holder opts in for that countersign and that record kind; never by default and never as a standing setting; the countersigner refuses a payload whose digest does not match the sealed record |
| any class, for the holder's own copy | the holder |

The two countersigner rows are separate consents. A countersigner is not an asker
of any tier.

## 3. Tiers

A responder decides a requester's tier from its own records and the transport's
authentication, never from what the requester declares.

| Tier | Ceiling: what a member may list | Default |
|---|---|---|
| `stranger` | `checkpoints`, `checkpoint_range`, `history_card/1`, `history_card/2` | all four |
| `identified` | the stranger ceiling, `standard_history/5`, `standard_history/6`, Service History derivations, `exchange_corroboration/1` and `settlement-disclosure/mesh-v1` | a person: `standard_history/5`; a node: `exchange_corroboration/1` |
| `counterparty` | the identified ceiling, `record`, `exchange`, `correlation`, `deal_half`, `adjudication` | all of it |
| `under_contract` | `range`, `full_history`, only when a signed contract's `evidence_obligations` names them | empty |

- `answers` lists each derivation by its name on the wire: a registered token, or
  the SHA-256 of the JCS form of the derivation's definition document for those
  named that way
  (`exchange_corroboration/1`, `settlement-disclosure/mesh-v1` and Service
  History).
- The schema admits any 64-character hex digest in `identified` and
  `counterparty`, because it cannot hold the definitions. A signer or adopter
  MUST refuse a digest unless it holds the definition document with that digest
  and the document is `exchange_corroboration/1`, `settlement-disclosure/mesh-v1`
  or a Service History definition it serves. A checker that cannot resolve a
  digest reads every question about it as `NOT_CHECKED`.
- `settlement-disclosure/mesh-v1` is the responder's signed count of the
  settlements its wallet reported terminal on one rail, on either side, as its
  definition counts them (distinct by payment hash), and the number of records
  in its own log under the checkpoint the answer is served at, which is not a
  rail ledger position. It holds nothing its definition excludes: no amount,
  payment reference, preimage, exchange id, counterparty, record body, count
  across rails or member naming the requester. Its ceiling is `identified`, so
  only a requester whose signed request the transport authenticated is answered
  it, and a member lists it only while the responder answers it.
- `standard_history/5` and `standard_history/6` are both the commerce card: a
  member may list either or both, and listing either turns the card on. They stay
  separate tokens: a member that lists only one promises only that one. The
  default still lists `standard_history/5`. A reader that predates `/6` refuses
  a member that lists it; it never skips the token.
- A token outside its tier's ceiling is refused. Each tier also answers what the
  tiers below it list, so dropping `history_card/1` from `stranger` drops it for
  `identified` and `counterparty` too, unless they list it themselves.
- A counterparty is answered the Service History derivations and
  `exchange_corroboration/1` that the responder serves, whatever the
  `identified` tier lists; a member lists in `counterparty` the ones it serves,
  and none it does not. Every other derivation follows the holder's list. `record`, `exchange` and `correlation`
  are answered only when every record the subject names names the requester.
- `standard_history/1` and the personal-history derivations are not in any
  ceiling. A responder that serves `standard_history/1` today keeps answering it
  under its own `standard_history` setting.
- A ceiling is what a member may list, not a promise that every responder answers
  each entry. A holder lists only what it answers; a node that refuses
  `history_card/1` does not list it.
- A responder whose unranged `checkpoints` or `history_card/1` answer no longer
  fits stops listing it and signs the file again, so both digests change.
- `range` and `full_history` are refused today under every setting, and
  `evidence_obligations` is not specified yet, so until it is, a signer or
  adopter MUST refuse a non-empty `under_contract.answers`.

## 4. Budgets

- Each tier has `budget: {asks, per, placeholder}`: at most `asks` requests in any
  `per` (a nonzero ISO 8601 duration in days, hours, minutes or seconds), counted per
  authenticated requester. Strangers have no identity, so their budget is one
  shared bucket and a finite one carries `"shared": true`. `asks: null` sets no
  limit.
- `budget` is required on every tier whose `answers` is not empty and on
  `stranger`, `identified` and `counterparty`. It MAY be absent on an empty
  `under_contract`.
- Every budget carries `"placeholder": true`: each default is a placeholder still
  to be calibrated, and a member with a budget without it is refused.
- `max_request_bytes` caps one request. It is not a budget.
- The stranger tier's own answers are never counted: a budget counts a
  requester's asks for what its tier does not list, so it bounds probing, not
  discovery. For the other tiers a budget counts every ask.
- A responder counts asks as it admits them, on its own clock, and does not count
  an ask it refuses at the limit. Past a budget it sends a signed
  `policy_declined`. `capacity_exceeded` stays the responder's own load.

## 5. Judged rows

`judged` lists rows by `{id, pack, version, digest}`. A judged row reads typed
fields only, never free text from the requester. Its only effects are to refuse
one request or to cap a tier for it; it never widens a tier and never produces
an admission NO on its own. Running a row needs a pinned judge in a published pack,
which does not exist yet. Until a responder can run a row it MUST refuse to sign
or adopt a member whose `judged` is not empty. A reader still reads such a member,
with every answer a row could change `NOT_CHECKED`.

## 6. `policy_mismatch`

A refusal is checked against the policy in force when the request was made, as
the asker retained it: the commitment digest, the file digest, the `policy`
member and the log id of the checkpoint the commitment carries. A later fetch never changes it. The result is `MATCH`, `MISMATCH` or
`NOT_CHECKED`. A tier is never taken from a label: the asker shows it from
evidence it holds.

| Input | Without it |
|---|---|
| the retained policy | `NOT_CHECKED` |
| the request was authenticated (the asker's own signature on it) | the stranger tier only |
| for each record the subject names, a record signed by the responder that names the asker as its counterparty | `identified` for that subject, and `NOT_CHECKED` for `no_such_subject` |
| a declared purpose, where a tier's entry requires one (none does in v0) | `MATCH` for a refusal of that derivation |
| a signed contract whose `evidence_obligations` names the subject (not specified yet) | `NOT_CHECKED` for `under_contract` |
| the policy's judged rows, if any, are known not to cap this request | `NOT_CHECKED` |
| for a `policy_declined`, the checkpoint the request's `expected_pin` names, signed by the responder, held when the asker asked, and of the same log (log id) as the checkpoint of the retained commitment | `NOT_CHECKED` for `policy_declined` |

An asker cannot know the responder's count, so a budget never decides the check:
a `policy_declined` of a request that a finite budget may have counted is
`NOT_CHECKED`. A responder that serves one window of its log at a time knows an
asker from the records of one window, so the log that answered may not name a
counterparty that another window's record proves, and may count a signed asker in
either signed tier whatever its evidence shows. An asker cannot tell whether a
responder serves one window at a time, so this applies to every responder: a
signed asker's
`policy_declined` is also `NOT_CHECKED` where the budget of either signed tier
(`identified` or `counterparty`) is finite, and where only a counterparty is
answered, with one exception: where every other premise of this section holds, it
is `MISMATCH` when the asker shows a record
signed by the responder that names it, included in the log that answered under a
responder-signed checkpoint the asker held, and states that its carriage
authenticated the request as the asker, and no budget of either signed tier could
explain the refusal. The inclusion is checked against the log of the retained
commitment, since a refusal carries no log id and a request without a pin has none.
Every `MISMATCH` that depends on a signed tier (`policy_declined`, `not_authorized`
or `no_such_subject`) rests on the asker's own statement that its carriage
authenticated the request, which no third party can check; a result shown to
anyone else says so.

A request the asker signed but sent without transport authentication is answered
as a stranger's, so an honest refusal of what only a signed tier is answered
(`policy_declined`, `not_authorized`, `no_such_subject`) is `NOT_CHECKED` unless
the asker states that its carriage authenticated the request as it; `not_authorized`
of an answer only a counterparty gets also needs a record naming the asker in the
log that answered, as `policy_declined` does. `derivation_unsupported` and refusals
of what a stranger is answered keep their verdicts. A responder never serves some
records it signed: one that cites a pack its owner holds as a conduct pack (a list
the owner keeps private), and request-answered, disclosure and policy records. An
honest `no_such_subject` for one refuses nothing the policy promised. Where the
asker's own copy of a record the subject names cannot rule this out, the asker sets
`may_be_unservable` on that record's proof in capsule-evidence's checker input, and
a `no_such_subject` for that subject is then `NOT_CHECKED`.

These readings and the two below change only what would otherwise be `MISMATCH`:
a refusal that the rest of this section reads `MATCH` or `NOT_CHECKED` stays so.

An `exchange` or `correlation` subject names every record the responder holds for
it, and a counterparty is answered only when all of them name it. The asker's own
list of those records cannot show that it is the whole set. So a refusal of such a
subject is `NOT_CHECKED` where it would rest on that list: `no_such_subject`, or
any other refusal where only a counterparty is answered.

A derivation that does not apply to the subject asked is promised by no policy, so
a refusal of it withholds nothing: where it would otherwise be `MISMATCH`, it is
`MATCH`. `history_card/1` and `history_card/2` apply to `full_history` and
`checkpoints`; `standard_history` and a Service History to `full_history`;
`exchange_corroboration/1` to `correlation`; `settlement-disclosure/mesh-v1` to
`full_history`. The name of a subject form or of
another answer, sent as a derivation, applies to nothing.

`policy_declined` does not say why, whatever the shape of the retained member:
this reading applies to every member shape, the earlier ones of §8 included.
Under the uniform refusal policy a responder
also sends it for coverage it cannot meet and a subject it does not hold, and a
derivation's definition may require it for a request it does not serve (Service
History does, for a request without a pin, for a subject other than
`full_history`, and for a pin off a period boundary). So it is read as policy
only when the asker's own evidence leaves no other cause: the checkpoint of the
last row above, on a request for `checkpoints`, or for `history_card/1` or
`history_card/2` over `checkpoints` or `full_history`, which that checkpoint
always answers. Every other `policy_declined` the tier lists is `NOT_CHECKED`:
under a freshness floor, for a pin to an earlier log (after a window roll), for
`checkpoint_range`, for record bodies, and for every other derivation. The rows
above on tiers, budgets and judged rows are the profile's; an earlier member has
none of them.

The retained commitment a `policy_declined` is checked against is the one the
asker fetched for this ask. A gap remains between that fetch and the ask: a
responder that serves only its current log and rolls it then, or that hands
over the pinned window then, refuses honestly, and the refusal can still read
`MISMATCH`. A responder that still holds the window answers the pin.

- `MISMATCH` when the policy lists the subject or derivation for a tier the asker
  has shown it holds, every input above is met, and the refusal withholds it:
  `derivation_unsupported`; `no_such_subject` for a subject the responder's own
  signed record proves; or, under `evidence-interop/1` or later, `not_authorized`, or
  `policy_declined` of a request no finite budget counts that the paragraphs
  above read as policy, for a derivation that applies to the subject.
- `MATCH` when the derivation does not apply to the subject and the refusal would
  otherwise be `MISMATCH`, when neither that tier nor a lower one lists it, when a required purpose
  is missing, when the commitment does not list the subject form, when the reason
  blames the request, or when a policy refusal under `evidence-interop/1` or later is of
  record bodies the policy gives no one.
- `NOT_CHECKED` otherwise, including: no policy held; `capacity_exceeded`; and
  `policy_declined` or `not_authorized` under `evidence-interop/0` or of a request
  over the size limit.

A `MISMATCH` is the finding `policy_mismatch`. It names the policy file digest,
the request digest and the refusal's digest. What an asker does with it is its
admission pack's to say.

## 7. Migration

| Earlier member | Reading under this profile |
|---|---|
| `history_segments: counterparties` or `prospective` | `counterparty` lists `record`, `exchange`, `correlation` |
| `history_segments: off` | `counterparty` lists none of them |
| `history_segments: peers` | narrowed to `counterparties`; a responder says that the setting was narrowed |
| `record_at_completion: counterparty` / `off`; `receipt` | sending the record is the holder's act and stays a holder setting; `counterparty` lists `deal_half` when on |
| `adjudications: deliver_to_subjects` / `off` | `counterparty` lists `adjudication` or not |
| `standard_history: on` / `off` | `identified` lists `standard_history/5` when it is `on` and the book answers it, and not otherwise |
| `share_standard_history` | `identified` lists the Service History derivations or not; this row does not set `counterparty`: a counterparty is answered the ones the responder serves either way, and a member lists those there (§3) |
| `share_exchange_corroboration` | `identified` lists `exchange_corroboration/1` or not; `counterparty` gets it either way, and it never releases `record` or `exchange` bodies |
| `advertise_evidence_requests`, `witness` | not disclosure; stay settings |
| `stranger_safe` | `stranger.answers` |
| `share_deal_half`, `share_deal_file` | `counterparty` lists `deal_half` |
| `under_contract: named_by_contract` | `under_contract` lists its ceiling once `evidence_obligations` exists |
| `unsigned_asks_per_week` | the stranger budget, per `P7D`, shared; `0` (today's no-limit setting) becomes `asks: null` |
| `never` | `private` (`items` is `payload_content`, `amounts_beyond_bands` is `amounts`, `counterparties_except_to_themselves` is `counterparty_identities`, `messages` is `free_text`, `rules` is `reasoning`; the other names are added as they are; `forum_exception_holders_own_copy_only` is the holder row of §2.1) |

The table reads what a setting asks for; a member lists only what its book
answers (§3). A book whose responder has no standard-history source, such as a
node that loop's `join.sh` makes and `capsulectl book respond` answers for,
answers no `standard_history` derivation, so its member lists none even though
its setting is `on`.

A sealed earlier policy keeps its own name and digest; nothing rewrites it.

## 8. Reading earlier shapes

Until a holder signs a `disclosure-pack/0` member, a reader checks an earlier
member by the rules it used before, and reads `NOT_CHECKED` above the stranger
tier. Two rules changed for every member shape: a `policy_declined` is a
`MISMATCH` only as §6 reads it as policy, so a request for what `stranger_safe`
lists that is not pinned that way is `NOT_CHECKED`; and a refusal of a derivation
that does not apply to the subject asked, where it would otherwise be `MISMATCH`,
is `MATCH`.
