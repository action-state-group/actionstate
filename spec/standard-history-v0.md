# Standard History Derivation, v0

**Status.** Informational, pre-Internet-Draft, kept in this repository beside the Personal-Agent
History Profile (`spec/personal-agent-history-profile-v0.md`, cited here as PH). It changes no
Internet-Draft, no part of the Minimum Evidence Interoperability Profile
(`spec/interop-profile-v3.md`, cited as IP) and no part of PH or its Outcome level. Where it needs
a rule that no other document states, it states the rule as its own and lists it under
[Open points](#10-open-points) (SH-1, SH-2, …).

**Deprecation.** `standard_history/1` (2026-12) and `standard_history/2`, `/3` and `/4` (2026-11)
are deprecated. All four stay defined by this document, and every card under them still verifies.
A holder may still answer `/1`, `/2` or `/3`. A requester asking for a new card asks for
`standard_history/5` or a later revision.

**The registry.** `REGISTRY.md` below is `spec/REGISTRY.md` of
<https://github.com/action-state-group/agent-action-capsule>, which this repository does not copy.

This document defines three things:

- the derivation `standard_history/1` (§3 to §6): one signed card, as of one anchor, that counts
  the holder's deals in a window the holder's policy sets. It is recipient-free: every requester
  the holder answers gets the same bytes. Its revision `standard_history/2` counts, in the same
  card, the deals whose agreed amount the holder's records do not give (§4, §5.3); a card under
  `/1` cannot count them. Its revision `standard_history/3` (§11) counts the deals of a shelf log
  of book facts from each deal's term rows, in the same three outcomes, counts among the deals that
  did not hold those the holder remedied and those where it did not honour a ruling, and carries
  the coverage start of that shelf log; `/1` and `/2` are unchanged by it. Its revision
  `standard_history/4` (§12) is `/3` except that it leaves no deal out for want of a witness time;
  `/1` to `/3` are unchanged by it. Its revision `standard_history/5` (§14) is `/4` except that it
  counts every deal in the window, shop purchases paid up front included, and says how many of
  them it counted; `/1` to `/4` are unchanged by it. Its revision `standard_history/6` (§15) is
  `/5` with the counts by kind added: returns and who recorded them, condition claims lost, and
  deliveries confirmed by the buyer or stated by the seller alone; `/1` to `/5` are unchanged by
  it. Its revision `standard_history/7` (§16) is `/6` with each ruled dispute counted as
  provisional or final, as of the card's time; `/1` to `/6` are unchanged by it. Its revision
  `standard_history/8` (§17) is `/7` with two seller tallies added: the disputes received on the
  holder's sales that it has not answered, and its sales by the forum classes their agreements
  name; `/1` to `/7` are unchanged by it;
- the deal member `counterparty_class` (§7), which under `/1` to `/4` decides whether a deal is
  counted, and under `/5` is disclosed in a count of its own;
- the record kind `receipt_document` (§8): a document the holder holds, sealed by its digest;
- the card statement and its check `card_registered` (§13): an opt-in registration of a card on a
  transparency service, whose Receipt shows that the card existed at a time.

A card is counts and nothing else. It never carries a name, an item, an amount, a counterparty,
a deal reference, a record digest or a ratio of two counts. Its only date is `since`, a year and
month (§4).

## Dependency boundary

**Owns:** the derivation tokens `standard_history/1` to `standard_history/8` (the registry they
belong to, `REGISTRY.md` §16, no longer lists them; this document defines them), the token family
`standard_history_slice_<currency>_<decade>/1` and its card `standard_history_slice/1` (§20),
the deal entry and the counting rules (§5, §11, §12, §14, §15, §16, §17), the card and its members (§4, §11.6,
§12, §14, §15, §16), the card properties (§6, §11.7, §12, §14, §15, §16), the member `counterparty_class` and its three values (§7), the record
kind `receipt_document` (§8), and the card statement and the check `card_registered` (§13).

**Uses unchanged:**

| Tag | Document | What this document takes from it |
|---|---|---|
| ER | `draft-mih-agent-evidence-request` -00 | the `full_history` subject [ER §3.1], a derivation named by a registered token and its declared field set [ER "Derivation", "Derivation-Scoped Disclosure"] |
| IP | `spec/interop-profile-v3.md` (`evidence-interop/3`) | the request and envelope (§6.1, §6.2), `anchor_inclusion` for a derivation (§6.2), the witness Receipt over an anchor, `cll-witness-receipt`, and its check `anchor_witnessed` (§6.2.2); for §13, that Receipt's one form, its receipt encoding rule, its check procedure and its witness policy, with another leaf entry; the value conventions (§5.2), lifecycle statements and their issuers (§11.2), the per-property vocabulary (§7.1) |
| SCITT | RFC 9943 (SCITT architecture) and RFC 9942 (COSE Receipts) | §13 only: the Signed Statement and its CWT `iss` and `sub`, the Transparent Statement, and the `receipts` header parameter (394) |
| PH | `spec/personal-agent-history-profile-v0.md` | the holder, the holder key and the deal (§1, §2) |
| EL | `draft-mih-agent-evidence-layer` -00 | the record header, its `record_type` and its correlation identifier, the epistemic types |
| SR | `draft-mih-agent-settlement-records` -00 | the amount triple (`value`, `assetCode`, `assetScale`) ("Amounts"), the counterparty half citation ("Citations Between Legs") |
| RES | `spec/evidence-result-v0.md` | the claim verdict `met`, `not_met`, `not_evaluable`, `out_of_scope` (§4) and the grade `self-attested` (§1) |
| EB | `spec/draft-mih-zhang-agent-disclosure-bundle-02.md` (`evidence-bundle/v2`) | only the Bundle, its `records`, its `completeness` members (`missing`), the disclosure overlay ("Bundle-Level Disclosures"), the padding leaf ("Non-Record Leaves") and the interval coverage and per-record membership claims ("Completeness Claims and Log Membership"), as the carriage of the material `counts_recompute` needs (§6 "Handing the material") |
| HF | `spec/history-frame-v0.md` | the History frame: its rules (§4), its parameters (§3), and this derivation's counting table and wording pack (§5, §6.1) |
| SF | `spec/shelf-forms-v0.md` | `/3` to `/5` only: the shelf log, its book facts and journal facts, the status value a fact commits to, the format-switch marker and the coverage start (§1, §3, §4.2), as the basis `/3` to `/5` count from (§11, §12, §14) |
| EBL | the evidencebook library, <https://github.com/action-state-group/evidencebook>, commit `a443a83a7f9dcf781b1a54ada98e37a286423ebe` | `/3` to `/5` only: the rule that computes a term row's status (`rowstatus/rowstatus.go`, design §4.2 of evidencebook#461), whose results a `/3` deal entry carries (§11.2, SH-11), and the whole-shelf handover and its checks (`shelf_handover.go`; its design `docs/design/461-shelf-facts.md` §2.7), the material of `/3`'s `counts_recompute` (§11.7) |

**Interop profile revision.** This profile is written against `evidence-interop/3`: IP is
`spec/interop-profile-v3.md` as of commit `f01e887eb20c3ecf5b04676a29f3cbdcf82c4044`. That revision
replaces `evidence-interop/0` to `/2`, and no request under those is answered any longer. The witness Receipt
beside a card (§3 "Inclusion") is the one of its §6.2.2: it is checked over the anchor, outside any
request or envelope. The card statement of §13 uses the same Receipt form over another leaf, also
beside the card.

**Does not define:** any record format of a deal, any disclosure policy format (it reads two
members of one, §5.1), who may receive a card, any trust policy, any ordering, score or grade of
holders, deals or counterparties, or what a recipient should conclude. It does not change
`history_card/1` [ER "The History Card"], the Basic level `personal_history_basic/1` or the
Outcome level `personal_history_outcome/1`.

## Instance of the History frame

`standard_history/1` and `standard_history/2` are instances of the History frame (HF), with the
same parameters. This section names their values; it changes no member, value, identifier or
vector of this document.

- **Parameters** (HF §3; the SH column of HF §6.1): `identification` `token`; `level`
  `recipient_free` (§3); `subject_form` `full_history`; `coverage_kind` `policy_window`, carried as
  `instance_text`: a card covers every deal of the holder's book at the anchor whose `agreed_at`
  is in the window the policy sets (§5.1), completeness is not asserted, and the card carries no
  coverage member; `aggregation` `window`; `answer_anchor` `any_checkpoint`; `streams` `one`;
  `embeds` `receipt_beside` (§3 "Inclusion": no `history_card/1` is carried); `stated_by`
  `responder` (§2); `claims` `none`;
  `interop_pin` `evidence-interop/3`; `non_recipient_refusal` `none`; `policy_digest`
  `policy_octets` (§5.1); `container` `none`.
- **Counting table:** `spec/history-frame/standard-history-1-table.json`, digest
  `31122b837d2bea44dd3f559ca90a69f666c146ebb3f1b4d9f7df1c1fd3d47c53`: the deal entry (§5.2), the
  card members and tallies (§4), the units deals and disputes, the card properties (§6), and the
  properties that may be `NOT_CHECKED`: `window_from_policy`, `as_of` and `counts_recompute`.
- **Wording pack:** `spec/history-frame/standard-history-1-pack.json`, digest
  `dcea1ee99942d0b4dc78b380b63f7854964d132925de18fdeb30b336e9877b74`: the display strings of §6
  "What a verifier shows".
- **`/3`'s, `/4`'s and `/5`'s parameters** are `/1`'s, all of them: SH's column of HF §6.1 holds
  for the five tokens. Its anchor is a shelf checkpoint, the checkpoint of one log (`streams` `one`), and the
  coverage start it carries (§11.5) is a card member, not a coverage kind: `coverage_kind` stays
  `policy_window`, carried as `instance_text`.
- **`/3`'s documents:** the counting table `spec/history-frame/standard-history-3-table.json`,
  digest `9672d76a964d863b50596a4c8f0fc8f7823fd157a30f225ec258c724b3d6b670`, and the wording pack `spec/history-frame/standard-history-3-pack.json`, digest
  `86da7c4ec596e54cd289cd3df857e4cba32af50e1cba313f63bcd05b1d8ed802` (§11).
- **`/4`'s documents:** the counting table `spec/history-frame/standard-history-4-table.json`,
  digest `38406ce224eaff3088759f07c0ec06fe63577bad742a60fdc86f6b5b7dec6bea`, and the wording pack
  `spec/history-frame/standard-history-4-pack.json`, digest
  `b3c8273673decfaeb38945f5c90a3b99b0ac633a0a291c3acd2cc4e6703bc930` (§12).
- **`/5`'s documents:** the counting table `spec/history-frame/standard-history-5-table.json`,
  digest `caa99362eedaf6b326540074aef49f5fb5b1772bc57f6293cdd4d08e9695f767`, and the wording pack
  `spec/history-frame/standard-history-5-pack.json`, digest
  `012162aa88de462f70e2448c6f058c34e2f0b4fd960fc70d4f28a73b4798ff1a` (§14).
- **`/2`'s documents:** the counting table `spec/history-frame/standard-history-2-table.json`,
  digest `c18c28b9830440fddb0d2963c6731da698b019d00606e3f3e4205dfb34c48a1a`, which adds to `/1`'s
  table the card member and tally `unpriced` (§4); and the wording pack
  `spec/history-frame/standard-history-2-pack.json`, digest
  `212fa32bf4a5193f4161ecc86059cf4b79bac9af183350a1800a05834797a564`, which adds the string that
  words it (§6).
- **Pinning.** Each token pins both of its documents' bytes (HF §5.4): any change to either of
  `/2`'s is a new token, and `/1`'s stay as they are; `standard_history/3`, `standard_history/4` and
  `standard_history/5` each pin their own two documents (§11, §12, §14), and any change to either of them is a new token too. Where a document and this text
  disagree, HF §6.3 applies.
- **Frame rules.** One holder key per card (HF §4.1), envelope acceptance (HF §4.3), card
  properties outside the IP §8 mapping (HF §4.4), acceptance (HF §4.5: a standard card, §6), no
  score, grade, ratio or ordering (HF §4.6) and differencing (HF §4.8; §9 "Differencing") are the
  frame's, and this document states each again where it applies them. Composition only by an
  evidence-backed key link (HF §4.7) is the frame's rule, which this document did not state
  before: cards under two holder keys compose only by such a link, never by being shown together.

## 1. Conventions

The key words "MUST", "MUST NOT", "REQUIRED", "SHALL", "SHALL NOT", "SHOULD", "SHOULD NOT",
"RECOMMENDED", "NOT RECOMMENDED", "MAY", and "OPTIONAL" in this document are to be interpreted as
described in BCP 14 (RFC 2119, RFC 8174) when, and only when, they appear in all capitals.

Terms from PH §1, IP §1 and ER §2 are used unchanged. This document adds:

- **Card:** the artifact of an answer under `standard_history/1`, `standard_history/2` (§4),
  `standard_history/3` (§11.6), `standard_history/4` (§12) or `standard_history/5` (§14).
- **Policy:** the holder's disclosure policy in force at the anchor, in whatever format the
  holder's host keeps it.
- **Window:** the span of deals a card counts, set by the policy (§5.1).
- **Deal entry:** the abstract facts about one deal that the counting rules read (§5.2).
- **Counted deal:** under `/1` to `/4`, a deal in the window whose `counterparty_class` is not
  `shop_preauth` (§7), and under `/3`, not left out either (§11.2); under `/5`, every deal in the
  window (§14).
- **Unpriced deal:** under `/2`, a deal whose entry carries no `amount`, because the holder's
  records do not give the deal's agreed amount (§5.2).
- **Tally:** a card member that holds counts. Every tally carries its own denominator, `of`.

All values follow IP §5.2: digests are 64 lowercase hexadecimal characters and times are RFC 3339
UTC with `Z` and seconds precision.

## 2. What a card says

A card answers "how did this holder's deals go, recently?" without showing any deal. A `/5` card
counts every deal in its window, a purchase whose payment was taken up front included, and says how
many of the deals it counted were such purchases (§14). A card under `/1` to `/4` counts only the
deals where the holder had to come through for the other party after the agreement: pay
afterwards, deliver, turn up, or describe it truthfully; a purchase whose payment was taken up
front, before anything else happened, is not counted there (§7). Under every token, a counted
deal's outcome says whether the holder came through for the other party, never whether the other
party did (§11.3). Every count is shown beside the total it is part of, so a reader sees "9 of 12",
never "75%".

The holder key signs every card (the envelope, IP §6.2). That is the holder's statement of the
counts. A recipient checks the card's form and its denominators without any further evidence
(§6). It checks the window only against the policy (SH-9), and recomputes the counts only from
deal entries, which it holds, shown complete, only when the holder hands it the records they are
read from (§6 "Handing the material"). Without them the counts are the holder's statement, and
without the policy so is the window; a verifier shows them as such, as the normal case and not as
a warning: the holder signed the counts, and recomputing them needs the whole stream.

## 3. The derivation

`standard_history/1`, `standard_history/2`, `standard_history/3`, `standard_history/4`,
`standard_history/5`, `standard_history/6`, `standard_history/7` and `standard_history/8` are derivation tokens [ER "Derivation"; `REGISTRY.md` §16] that this document defines. A request for any of them is the IP request
[IP §6.1] with:

- `subject` `{"full_history": null}` [ER §3.1]: the holder's stream;
- `coverage` `{"expected_pin": <the anchor>}`;
- `derivation` `"standard_history/1"`, `"standard_history/2"`, `"standard_history/3"`,
  `"standard_history/4"`, `"standard_history/5"`, `"standard_history/6"`, `"standard_history/7"` or
  `"standard_history/8"`;
- `profile` `"evidence-interop/3"`.

Everything §1 to §9 say of a card holds under `/1` and `/2` unless it names one, under `/3`
as §11 says, under `/4` as §12 says, under `/5` as §14 says, under `/6` as §15 says, under `/7` as §16 says, and under `/8` as §17 says. A responder answers a request with a card of the token the request names, never of
another one. A
responder whose records do not give a deal's agreed amount cannot fill that deal's `/1` entry
(§5.2), so it cannot answer `/1`: it refuses the request with reason `no_such_subject` [IP §6.3,
ER "The Signed Refusal"]. It never leaves the deal out of a `/1` card, and it never fills an
amount it was not given; it can answer `/2`.

The responder answers with an IP envelope [IP §6.2] whose `artifact` is UTF-8 of JCS of the card
(§4).

- **Recipient-free.** The token carries no recipient, and nothing in the card depends on who
  asked. The card is caller-invariant for (subject, anchor, derivation) [ER §5]: the policy, the
  deals and their entries are all read from the holder's book at the anchor.
- **Who is answered** is the holder's policy, not this document. A responder that declines a
  requester refuses `policy_declined` or `not_authorized` [IP §6.3].
- **Declared field set.** The card's members (§4). The card reveals no record, no record member
  and no record digest [ER "Derivation-Scoped Disclosure"]. The material of §6 "Handing the
  material" is not part of this answer: it is handed to one recipient, under the holder's own
  disclosure policy, and the card's bytes are the same with or without it.
- **Inclusion.** IP registers no verification-material kind for a derivation's artifact, so
  `anchor_inclusion` is `NOT_CHECKED` for a card [IP §6.2, P-13], as for PH §6.1. A card answer
  carries no `verification` member. The anchor's witness Receipts travel beside the card, as for
  `history_card/1`, each a `cll-witness-receipt` [IP §6.2.2]. How they travel is the host's, as
  for the policy (SH-9). A verifier that holds them runs `anchor_witnessed` [IP §6.2.2] over the
  card's `anchor`. A Receipt covers the anchor, not the card, so `anchor_inclusion` stays
  `NOT_CHECKED` whatever it reports. A holder MAY also register the card itself on a transparency
  service and carry that Receipt beside the card (§13); it shows that the card existed at a time,
  not that it is under the anchor, so `anchor_inclusion` stays `NOT_CHECKED` with it too.

## 4. The card

A `/1` card is a JSON object with exactly these members, all REQUIRED. A `/2` card has exactly
the same members and `unpriced`, all REQUIRED:

| Member | Value |
|---|---|
| `derivation` | the token: `"standard_history/1"` or `"standard_history/2"` |
| `holder_kind` | `"person"` or `"node"`: the kind of holder the holder key answers for, as the holder's own controller declaration states it |
| `controller_class` | the class of that declaration: `"person_declared"` on a `person` card and `"node_declared"` on a `node` card, and no other value in `/1` or `/2`. Finer classes of a node's declaration are SH-5 |
| `anchor` | the anchor the card is as of: equal to the envelope's `anchor.digest` |
| `since` | the year and month of the holder stream's first checkpoint, `YYYY-MM` |
| `window` | the policy's window (§5.1): `{"months": N}` with `N` a positive integer, or `{"all": true}` |
| `policy` | the digest of the policy in force at the anchor (§5.1) |
| `in_window` | tally: `of` (deals in the window), `counted`, `not_counted` |
| `class_missing` | tally: `of` (counted deals), `count` (counted deals that carry no `counterparty_class`) |
| `outcomes` | tally over counted deals: `of`, `held`, `did_not_hold`, `undecided` |
| `bands` | an array of band tallies (below) |
| `unpriced` | `/2` only. Tally over counted unpriced deals: `of`, `held`, `did_not_hold`, `undecided` |
| `roles` | tally over counted deals: `of`, `provided`, `bought` |
| `happened` | tally over counted deals: `of`, `stamped_by_both`, `receipt_only`, `no_record` |
| `disputes` | `{"raised": D, "received": D}`, each `D` a dispute tally (below) |

**A band tally** is `{"currency", "decade", "of", "held", "did_not_hold", "undecided"}`: the
counted deals in one value band (§5.3), by outcome. `currency` is an SR `assetCode`: three
uppercase ASCII letters (an ISO 4217 alphabetic code, or `BTC`), or a CAIP-19 asset type
(`namespace:reference/asset_namespace:asset_reference`, each part in CAIP-19's character set and
length). `decade` is an integer, negative for amounts below one unit, or `null` for a zero amount.
`bands` holds one entry per band that has at least one counted deal, sorted by `currency` (code
point order), then by `decade`, the `null` band first.

**A dispute tally** is `{"of", "by_outcome", "by_forum"}`. `of` is the number of disputes.
`by_outcome` is `{"of", "open", "for", "against", "split", "no_finding", "withdrawn"}`, and
`by_forum` is `{"of", "auto", "network", "rail", "external"}` (§5.4).

**Counts.** Every number on a card is an integer of at most 2^53 - 1 in magnitude, and every
number but a band's `decade` is 0 or more. The card travels as JCS, which writes the number 75.0
as 75, so what counts is the value, not how it was written. A card never carries a ratio, a share,
a percentage, a mean or a score.

**Denominators.** Every tally carries `of`. In every tally but `class_missing`, the other counts
partition `of`: they sum to it. `class_missing.count` is at most its `of`. The tallies agree with
each other:

- `in_window.counted` equals `class_missing.of`, `outcomes.of`, `roles.of` and `happened.of`;
- the bands' `of` sum to `outcomes.of`, and for each outcome the bands' counts sum to that
  outcome's count. On a `/2` card, the bands and `unpriced` together do: the bands' `of` and
  `unpriced.of` sum to `outcomes.of`, and for each outcome the bands' counts and `unpriced`'s
  count sum to that outcome's count;
- in each dispute tally, `by_outcome.of` and `by_forum.of` equal its `of`.

No other member is allowed in either token's card, at any level. Any change to a member, a value
list or a counting rule of `/2` is `/3`, and `/1` stays as it is. Nothing is extended in place.

**Example** (members in JCS order):

```json
{"anchor": "<64 hex>", "bands": [{"currency": "USD", "decade": 1, "did_not_hold": 0, "held": 2, "of": 3, "undecided": 1}],
 "class_missing": {"count": 1, "of": 3}, "controller_class": "person_declared", "derivation": "standard_history/1",
 "disputes": {"raised": {"by_forum": {"auto": 0, "external": 0, "network": 0, "of": 0, "rail": 0},
                         "by_outcome": {"against": 0, "for": 0, "no_finding": 0, "of": 0, "open": 0, "split": 0, "withdrawn": 0}, "of": 0},
              "received": {"by_forum": {"auto": 0, "external": 0, "network": 0, "of": 0, "rail": 0},
                           "by_outcome": {"against": 0, "for": 0, "no_finding": 0, "of": 0, "open": 0, "split": 0, "withdrawn": 0}, "of": 0}},
 "happened": {"no_record": 0, "of": 3, "receipt_only": 1, "stamped_by_both": 2}, "holder_kind": "person",
 "in_window": {"counted": 3, "not_counted": 1, "of": 4}, "outcomes": {"did_not_hold": 0, "held": 2, "of": 3, "undecided": 1},
 "policy": "<64 hex>", "roles": {"bought": 1, "of": 3, "provided": 2}, "since": "2026-03", "window": {"months": 3}}
```

The `/2` card over the same deals, none of them unpriced, has `derivation`
`"standard_history/2"` and also carries
`"unpriced": {"did_not_hold": 0, "held": 0, "of": 0, "undecided": 0}`.

## 5. Counting

### 5.1 The policy and the window

The card reads two members of the policy in force at the anchor, through the policy's own format:

- its **digest**, the SHA-256 of the policy's octets as held, which the card carries as `policy`;
- its **window**: a number of months `N`, or everything.

The window ends at the anchor's time `T`, the time of the checkpoint the anchor names. For
`{"months": N}` it starts at `S`: the same time of day as `T`, on the same day of the month, `N`
calendar months before `T`; when that month has fewer days, on its last day. A deal is **in the
window** when its `agreed_at` (§5.2) is at or after `S` and at or before `T`. For `{"all": true}`
every deal whose `agreed_at` is at or before `T` is in the window, and so it is for
`{"months": N}` when `S` would fall before year 1, the first year an IP §5.2 time names. A
policy's `N` is a whole number: 3.0 is 3, as JCS writes it.

Under `/6` to `/9` a record's time is compared with `T` to the second, as each states it, so a
record stamped later than `T`, one in the anchor's own minute included, does not yet exist on that
card even when the anchor's checkpoint covers it, and can count only on a card whose anchor's time is
at or after the record's.

The card's `window` is the policy's window, exactly. A card with any other window is not a
standard card (§6 `window_from_policy`), whatever its counts. A holder who sends a wider window
to one requester sends a different disclosure, never a `standard_history/1` or `/2` card (SH-6).

### 5.2 The deal entry

The counting rules read one deal entry per deal the holder's stream holds at the anchor. These
are names for what the rules need, not record members a deal must carry. A host fills them from
its own records (SH-2):

| Member | Presence | Value | Filled from |
|---|---|---|---|
| `deal` | REQUIRED | non-empty text | the deal reference (PH §1) |
| `agreed_at` | REQUIRED | RFC 3339 time | when the holder's book committed the deal's terms |
| `counterparty_class` | OPTIONAL | §7's three values | the deal's `counterparty_class` member (§7) |
| `role` | REQUIRED | `provided` or `bought` | `provided` when the holder sold or provided; `bought` when the holder paid |
| `amount` | REQUIRED in `/1`; OPTIONAL in `/2` | the SR amount triple | the deal's agreed amount [SR "Amounts"]. Under `/2`, absent when the holder's records do not give it |
| `outcome` | REQUIRED | `held`, `did_not_hold` or `undecided` | the verdict of the deal's outcome claim [RES §4]: `met` is `held`, `not_met` is `did_not_hold`, and anything else, a missing claim included, is `undecided` |
| `happened` | REQUIRED | `stamped_by_both`, `receipt_only` or `no_record` | §5.5 |
| `disputes` | REQUIRED | an array, possibly empty, of `{"side", "outcome", "forum"}` | §5.4 |

A deal entry is never disclosed by a card. A host MUST NOT fill a member from text it was not
given for that member: a deal it cannot classify is `undecided`, `no_record` or without
`counterparty_class`, never guessed. So too for `amount` under `/2`: a deal whose records do not
give its agreed amount has no `amount`, never an estimated or zero one, and a host whose records
give the amount fills it. A zero amount (`value` `"0"`) is an amount the records give, not a
missing one.

### 5.3 Counted deals and value bands

- A deal in the window is **counted** unless its `counterparty_class` is `shop_preauth`. A deal
  without `counterparty_class` is counted, and also counted in `class_missing.count`.
- `in_window` counts every deal in the window: `counted`, and `not_counted` for those whose
  `counterparty_class` is `shop_preauth`.
- Every other tally counts counted deals only. A deal that is not counted adds nothing else to
  the card: not its outcome, its role, its band or its disputes.
- A counted deal's **value band** is (`currency`, `decade`): `currency` is its amount's
  `assetCode`, which MUST be of §4's form; `decade` is floor(log10(`value` / 10^`assetScale`)),
  computed exactly as the number of decimal digits of `value` minus `assetScale` minus one
  [SR "Amounts"]. So decade 0 is 1 to below 10 units, decade 1 is 10 to below 100, and decade -1
  is 0.1 to below 1: 250 satoshi (`value` `"250000"`, `assetScale` 11) is decade -6. A deal whose
  `value` is `"0"` is in its currency's band whose `decade` is `null`. A band shows the size of a
  deal to a power of ten, never its amount.
- Under `/2`, a counted unpriced deal is counted like any other counted deal: in `in_window`,
  `class_missing`, `outcomes`, `roles`, `happened` and its disputes. It has no value band: it is
  in `unpriced`, by its outcome, and in no band, not even a zero-amount band. A card carries no
  amount and no sum of amounts, so it adds to no sum either. A counted deal that is not unpriced
  is in its band and never in `unpriced`.

### 5.4 Disputes

Each entry of a deal's `disputes` is one dispute about a record of the deal: an IP §11.2
`disputes` statement whose target is a record of the deal.

- `side` is `raised` when the holder key issued the statement, and `received` otherwise.
- `outcome` is `open` while no resolution of it is held, and otherwise what the resolution
  found for the holder: `for`, `against`, `split`, `no_finding`, or `withdrawn` when the issuer
  withdrew it.
- `forum` is the class of the process that resolves it: `auto` (a rule the two parties agreed to
  in advance), `network` (a process the parties' network provides), `rail` (the payment rail's
  own dispute process) or `external` (anyone else). An open dispute is counted by the forum it
  was raised in.

A dispute tally counts the disputes of counted deals by `side`. Within it, `by_outcome` and
`by_forum` each count every dispute once. How a host reads `outcome` and `forum` from the
resolving process's statement is SH-7.

### 5.5 How it happened

`happened` says how strongly the holder's book shows that the deal took place:

- `stamped_by_both`: the holder's book holds the other party's half of the deal, cited with
  `citation_purpose` `counterparty_half` [SR "Citations Between Legs"; `REGISTRY.md` §11],
  and that half's own checks accept it;
- `receipt_only`: it does not, and it holds the holder's own record that the deal took place,
  such as one of its settlement legs or a `receipt_document` (§8);
- `no_record`: neither.

`receipt_only` is never shown like `stamped_by_both`, and `no_record` is not a failure: one side's
record missing is not disagreement.

## 6. Card properties

A verifier reports these properties of a card, in the IP §7.1 vocabulary [SH-1]. It checks a card
under the token the request named: a `/1` card answering a `/2` request, or a `/2` card answering
a `/1` request, fails `card_form`.

| Property | Check | Needs |
|---|---|---|
| `card_form` | the card carries exactly §4's members for the token, at every level, with the values §4 fixes for each; `since` is `YYYY-MM` in ASCII digits; each `currency` is of §4's form; `bands` is sorted as §4 says, with no two entries for one band. It does not check that a tally carries `of`, or that a count is an integer | the card |
| `counts_integral` | every JSON number in the card, at every level, is an integer of at most 2^53 - 1 in magnitude, and 0 or more except a band's `decade` (§4 "Counts") | the card |
| `denominator` | every tally carries `of`; its counts partition `of` (for `class_missing`, `count` is at most `of`); every band's `of` is 1 or more; the tallies agree as §4 says. `NOT_CHECKED` when `card_form` or `counts_integral` is `FAIL` | the card |
| `window_from_policy` | the card's `window` equals the policy's window, and its `policy` the policy's digest. `NOT_CHECKED` without the policy | the policy's two members (§5.1) |
| `as_of` | the card's `anchor` equals the anchor the envelope names, and its `since` is the year and month of the stream's first checkpoint. `NOT_CHECKED` without the anchor | the anchor, its time, the first checkpoint's time |
| `counts_recompute` | every count of the card equals the count §5 derives, over the card's own `window`, from the deal entries. `NOT_CHECKED` without the deal entries of every deal the stream holds at the anchor, shown complete (§6 "Handing the material"), or without the anchor, or when `card_form`, `counts_integral` or `denominator` is not `PASS`. It does not need the policy: whether the card's window is the policy's is `window_from_policy` | the deal entries of every deal the stream holds at the anchor, shown complete; the anchor's time |

A card is a **standard card** when every property is `PASS` or `NOT_CHECKED`, and `card_form`,
`counts_integral` and `denominator` are `PASS`: HF §4.5's rule, with `window_from_policy`, `as_of`
and `counts_recompute` as the properties that may be `NOT_CHECKED`. A verifier that does not hold the deal entries
reports `counts_recompute` `NOT_CHECKED` and shows the counts as the holder's statement under the
holder key, not as recomputed. A property `FAIL` means the card is not a standard card: a
verifier shows none of its counts.

The card properties never change an envelope property or an IP §8 status. A card makes no outcome
claim for a requirement to meet, and a requirement is never `SATISFIED` from a card alone.

**Handing the material (SH-3).** A holder that wants a recipient to recompute a card's counts
hands it `evidence-bundle/v2` Bundles [EB], one per log the anchor commits. This adds no member,
derivation or token, and it is not a disclosure of SH-6: it changes neither the card nor its
`coverage_kind`. Each Bundle's `records` are Capsules: the records the deal-entry mapping of the
host's profile reads (SH-2), including the sealed records whose payloads carry the Results, the
counterparty halves and the dispute statements. The holder includes only the records its own
disclosure policy lets this recipient have, a policy this document does not define; the recipient
learns nothing it may not already see. A Bundle's `root` is any record it carries and means
nothing here, and its `completeness.records_mode` is not read: it describes citation closure from
the `root`, not coverage.

The recipient's verifier forms the deal entries (§5.2) by the host profile's mapping and reports
which mapping it applied; with none for the card's host, `counts_recompute` is `NOT_CHECKED`. It
passes the deal entries to the check only when it has shown **coverage**:

- **(a)** the anchor's own log: every leaf from `seq` 1 to the anchor is a supplied record with
  its per-record membership established, or a `padding` leaf [EB "Non-Record Leaves"], none listed
  in `completeness.missing`, and the interval coverage claim established against the anchor [EB
  "Completeness Claims and Log Membership"], neither claim labelled `checkpoint_unverified`. A
  non-record leaf of any type but `padding` is not accepted: EB checks nothing further about it, so
  it could hide a deal record;
- **(b)** every other log the anchor commits, none excluded: the same, from `seq` 1 to the extent
  the anchor commits for it. A recipient cannot tell a log the mapping reads from one it does not
  unless it holds it. The set of committed logs must be in a form the recipient can check against
  the anchor. An anchor that commits its logs through a salted or sparse tree does not enumerate
  them, and this revision defines no disclosed form of that set (SH-10): for such an anchor
  coverage cannot be shown, and `counts_recompute` is `NOT_CHECKED`.

With coverage shown, a payload member the mapping reads that a Bundle withholds [EB "Bundle-Level
Disclosures"] still makes the result `NOT_CHECKED`: a missing input would otherwise read as
`undecided`, `no_record` or no `counterparty_class` (§5.2) and turn an honest card into a `FAIL`.
Otherwise the check runs: every count equal is `PASS`, any difference `FAIL`. A `FAIL` therefore
never comes from a partial handover, and the holder's own number of deals, `in_window.of`, is never
what shows completeness. A card with `in_window.of` 0 recomputes `PASS` over coverage with no deal
in it.

The consequence is stated plainly: `PASS` needs every record of every log the anchor commits, deal
records and others. A disclosure policy that shows a recipient only its own deals leaves
`counts_recompute` `NOT_CHECKED` for any holder with other deals; a verifier shows that as the
card's counts being the holder's statement (above), not as a defect of the card or the holder.

**What a verifier shows** for a standard card, in this order: that the counts cover counted deals
in the stated window, how many deals in it were not counted, and how many counted deals are
`undecided`; on a `/2` card, how many counted deals have no recorded amount and so are in no
band, as `unpriced.of` of `outcomes.of`; each count with its `of` on the same line; which checks ran and which did not,
including `anchor_inclusion` `NOT_CHECKED`, `anchor_witnessed` with its status, `card_registered`
with its status when a card statement came with the card (§13.4), and, without
their inputs, `window_from_policy`, `as_of` and `counts_recompute` `NOT_CHECKED`. It shows the
bands grouped by `currency`, each band with its own currency, and never merges bands of two
currencies into one row or shows a band in another currency: amounts in different assets are never equal or converted [SR "Amounts"
rule 4]. It shows `unpriced` apart from the bands, never as a band, a currency or a zero amount. It shows no ratio of two counts, in figures, words or a graphic, but for the outcome bar
below, which draws the counts and is not itself a ratio; and it never ranks or grades the holder.

**The outcome bar.** A verifier MAY draw the `outcomes` tally's `held`, `did_not_hold` and
`undecided` counts as one bar (HF §4.6 "A count bar"): three segments, in that order, the lengths
of the three counts out of `of`, drawn with the three counts and each count's `of` shown beside
the bar, as above. `undecided` is drawn in a tone that is neither the colour of
`held` nor of `did_not_hold`. No other tally of the card is drawn as a bar, the bar never replaces
the counts, and a card whose `outcomes.of` is 0 has none. This display rule has no vector: a vector
checks a card's properties (§6), not how a verifier draws it.

**The witness line.** A witness Receipt covers the anchor, the snapshot the card states it is as
of, and not the card's counts (§3). A verifier that ran `anchor_witnessed` [IP §6.2.2] over the
card's `anchor`, with a witness policy the relying party set, and got `PASS` MAY say that the
snapshot was witnessed: at the anchor's witnessed time and by the witness IP §6.2.2 pairs with it,
named as the relying party's policy names it, or with no time when no passing Receipt has one. It
shows that a witness entered that anchor digest in its log, not that the anchor is a well-formed
checkpoint of the holder's log, nor that it is the anchor the envelope names; `as_of` checks that. It says so only of a standard card. It MUST NOT pair one
Receipt's time with another Receipt's witness, and it MUST NOT say or imply that the witness
checked, saw or confirmed the counts, the deals or the card: those stay the holder's statement
under the holder key. Otherwise, with a Receipt that came with the card, the verifier
MAY say that one came with it and that it was not checked, or say nothing about a witness; it
MUST NOT say that a witness saw, checked or witnessed the snapshot or the card.

**Vectors.** `vectors/standard-history-v0/` holds positive cards, among them a window across a
year end, a sub-unit deal with a negative decade and a zero amount, and negatives each failing the
property named: a share stated as a fraction (`counts_integral`), a percentage member
(`card_form`), a count without its denominator (`denominator`), tallies that disagree
(`denominator`), a shop purchase counted (`counts_recompute`), a window not in the policy
(`window_from_policy`), a counterparty member (`card_form`), a free-text `currency`
and a free-text node `controller_class` (`card_form`), a `since` finer than a month or in other
digits (`card_form`), bands out of order or repeated (`card_form`), an empty band
(`denominator`), and another anchor (`as_of`), among others. The `/1` cases are in `vectors.json`.
The `/2` cases are in `vectors-2.json`: a card with two unpriced deals of different outcomes,
which the totals count and no band does, and negatives each failing the property named: the
unpriced deals left out of every tally (`counts_recompute`), counted in a band (`counts_recompute`), counted in `unpriced`
but not in the outcomes (`denominator`), a `/2` card without `unpriced`, a `/1` card with it, a
`/1` card answering a `/2` request and the reverse (`card_form`), and `unpriced` with a currency
(`card_form`).

## 7. `counterparty_class`

`counterparty_class` is a deal-level member: what kind of party the holder dealt with. Under `/1`
to `/4` it decides whether the deal is counted (§5.3); under `/5` every deal in the window is
counted, and the card discloses how many counted deals were `shop_preauth` (§14). Its value is one
of:

| Value | Meaning | Counted under `/1` to `/4` | Counted under `/5` |
|---|---|---|---|
| `person_agent` | the other party is a person, through their agent | yes | yes |
| `business_agent` | the other party is a business, through its agent, and the holder still had to come through after the agreement | yes | yes |
| `shop_preauth` | a purchase from a shop whose payment was authorized up front, before anything else happened | no | yes, and in `shop_preauth.count` |

- A deal's records carry `counterparty_class` on at most one record, as a top-level member of
  that record's payload. A host reads a deal whose records carry it on two or more records as
  lacking it.
- It is set by whatever recorded how the deal was paid, for example a payment adapter: a card
  pre-authorization is `shop_preauth`. A payment after the agreement, such as an invoice paid
  later, is not. Without it a deal is counted, and the card counts the deal in
  `class_missing.count`.
- It is the recording party's own statement. A verifier MUST NOT present it as checked by
  anyone else.
- Carrying it on a settlement terms leg needs a revision of SR, whose `settlement` member is a
  closed set (SH-8).

## 8. `receipt_document`

A `receipt_document` record seals, by digest, a document the holder holds about a deal: a
receipt the other party or a payment service sent by mail or through an application, for
example. It is a record kind: its record header's `record_type` is `"receipt_document"` [EL], and
its correlation identifier is the deal reference. Its payload has exactly these members:

| Member | Value |
|---|---|
| `document_digest` | the SHA-256 of the document's octets exactly as held, 64 lowercase hex characters |
| `media_type` | the document's media type, for example `"message/rfc822"` |

- The record never carries the document. The document stays with the holder.
- The record is the holder's statement that it held a document with that digest when the record
  was committed. A claim that rests on it alone has grade `self-attested` [RES §1]. Its
  `epistemic_type` is `producer_claim` [`REGISTRY.md` §17].
- It makes "the holder's receipt only" checkable later: a holder who releases the document lets
  the recipient recompute `document_digest` and see that the record committed to it. That shows
  the document existed when the record was committed, not that what it says is true, and not
  that its issuer signed it. A signature the document carries (for example a mail signature) is
  checked, if at all, by the Outcome level's verifier-statement form
  (`spec/personal-agent-history-outcome-v0.md` §5.3), never by this record.
- A `receipt_document` record is not in PH §3's or the Outcome level's closed lists of record
  kinds, so a History at those levels never carries one. The card counts it only through
  `happened` (§5.5).

## 9. Security and privacy considerations

- **Counts only.** A card carries no deal, deal reference, record digest, amount, item or party,
  and no date but `since` (§4). `bands` shows a deal's size only to a power of ten, and only in
  aggregate. `unpriced` shows only how many counted deals have no recorded amount. A `currency` is an asset code, never free text, but a CAIP-19 asset type names a
  token contract, and a token one business issued can name that business. Which deals a card
  counts, and so which asset codes it shows, is the holder's control through the policy.
- **The holder's levers.** The holder's own records set `counterparty_class` and the outcome
  claim. Under `/1` to `/4`, marking a deal `shop_preauth` takes it out of every count but
  `in_window`; under `/5` it takes it out of none, and only moves it into `shop_preauth.count`
  (§14). Never recording an outcome claim leaves it `undecided`. The card shows both, as
  `in_window.not_counted` (under `/5`, `shop_preauth.count`) and `outcomes.undecided`, and a
  verifier shows them (§6). Under `/2`,
  never recording a deal's amount takes it out of the bands but not out of any other count: the
  card shows it as `unpriced`, and a verifier shows that too. Leaving out the amount never hides
  the deal, and `/1` gives a host no way to leave the deal out instead (§3).
- **Small counts.** A card with few deals in a band, or one dispute, can still tell a recipient
  who knows one of the deals something about it. The window and the bands are the holder's
  control, through the policy.
- **Differencing.** A card counts over a window that ends at any anchor, with no floor (§5.1).
  Two cards at consecutive anchors can be subtracted, and the difference can isolate one deal:
  a recipient that holds both learns about the deals that entered or left the window between
  them, even though each card alone shows deals only in aggregate. This document sets no floor
  and no period rule (HF-1). A holder key that also serves Standard Histories under
  `inference-service-history/0`, `/1` or `/2` serves no `standard_history/1` or `/2` card: a holder that serves both
  under the same key is out of conformance by ISH's text already
  (`spec/inference-service-history-profile-v0.md` §6.1 item 8; HF §4.8).
- **Same bytes for every requester.** A card is recipient-free (§3): two requesters who compare
  their cards learn only that they asked the same holder at the same anchor. A recipient that does
  not hold the policy cannot check the window (§6 `window_from_policy` `NOT_CHECKED`), so a card
  with another window is then the holder's statement too.
- **The holder's statement.** The holder key signs the counts. Without deal entries shown
  complete a recipient cannot recompute them (§6). A valid signature never shows that the counts are right, only that
  the holder stated them.
- **Handed material.** The Bundles of §6 "Handing the material" hold only records the holder's
  own policy lets this recipient have, so they disclose nothing beyond it. With the anchor's log in
  hand, whether a handover is partial or complete tells the recipient nothing the log sizes the
  anchor commits do not already show. The Bundles are per recipient and are not a
  `standard_history/1` answer.
- **No grading.** As HF §4.6: this document defines no score, grade, ratio or ordering, and a
  verifier that follows it shows none. The outcome bar §6 allows draws the same three counts; it is
  not a ratio and never a rate.

## 10. Open points

| # | Point |
|---|---|
| SH-1 | The card properties (§6) as properties in IP's vocabulary that are not IP §7.2 envelope properties and never enter the IP §8 mapping, as PH's PA-10. The History frame states this for every instance (HF §4.4). |
| SH-2 | Filling the deal entry (§5.2) from a host's records: which record gives `agreed_at`, `role` and `amount`, and which claim is a deal's outcome claim. A host profile states its mapping, as `spec/deal-reconcile-contract-v0.md` §4.2 does for a half. |
| SH-3 | Closed (§6 "Handing the material"): the carriage is one `evidence-bundle/v2` per log the anchor commits, and `counts_recompute` needs coverage shown. ER asks a derivation's result to be re-derivable by the requester; this revision meets that only with that material, and only where coverage can be shown (SH-10). |
| SH-4 | Closed for the anchor: a card's page checks the anchor's witness Receipts with `anchor_witnessed` (IP §6.2.2, §6 "The witness line"). Closed for the card's existence: a holder may register the card on a transparency service, and `card_registered` checks the Receipt (§13). Still open: a verification-material kind that proves a derivation's artifact against the anchor (IP P-13), as PH's PA-13, without which `anchor_inclusion` stays `NOT_CHECKED`; §13's Receipt proves inclusion in a service's log, not under the anchor, and no Receipt says anything about a card's counts. Also open: carrying the Receipts in the envelope's `verification` instead of beside the card. |
| SH-5 | Finer `controller_class` values for a node's declaration, and the node's further counts, such as counts per tier of paired answers and of referee findings. This revision defines a `node` card with the same members as a `person` card. The further counts belong in a separate derivation token for nodes, so that `/1` and `/2` stay the same for every holder. |
| SH-6 | A disclosure wider than the policy's window, sent to one requester at the holder's choice. It declares the IP §6.7 coverage kind `holder_selected` and is never a `standard_history/1` or `/2` card. |
| SH-7 | Reading a dispute's `outcome` and `forum` (§5.4) from the resolving process's statement: IP §11.2.6's statuses (`open`, `upheld`, `dismissed`, `conflicting`) do not say for whom a resolution found, and IP names no forum. |
| SH-8 | Carrying `counterparty_class` in SR's terms leg, whose `settlement` member is closed in -00. Until a revision lists it, it is carried in another record of the deal (§7). |
| SH-9 | Handing a recipient the policy, or the two members of it the card reads (§5.1), so that `window_from_policy` can run. Until a carriage is defined, a recipient's verifier reports it `NOT_CHECKED`, and the window is the holder's statement. |
| SH-10 | A disclosed, checkable form of the set of logs an anchor commits, for an anchor that commits them through a salted or sparse tree, such as a batching tree whose root is a parent log's entry. Without it, coverage (b) of §6 "Handing the material" cannot be shown for such an anchor, and `counts_recompute` stays `NOT_CHECKED`. |
| SH-11 | Restating, in this repository, the rule that computes a term row's status (§11.2). `/3` cites EBL's rule (`rowstatus/rowstatus.go` at the commit the dependency table pins) and does not restate it; until it is restated, a second implementation of a host computes row results to EBL's vectors (`testdata/row-status/`). |
| SH-12 | Closed (§11.2 `left_out`; §12): `/3` follows evidencebook#461 acceptance 9 and leaves out a deal only when its agreement names a witness and the holder holds no time from one; it counts a deal whose agreement names none, its rows local (§11.6 `local_times`), as acceptance 3 gives a shelf with no witness a card whose statuses are local. The target design's "a deal with no witness that both accept ... a card tallies it as not counted" (§4.1) is not followed. `/3` stays as it is (§11.6). `/4` follows the later decision that design records (evidencebook#578): a started deal with no witnessed time is counted and disclosed in `local_times`, whether or not its agreement names a witness, so `/4` has no `left_out` and no `not_counted` tally, and its deal entry carries `no_witness_time` (§12). |
| SH-13 | A window membership rule that a reader without status openings can check, such as the first witnessed time of a book's first fact in place of `agreed_at`, with a check of a window alone instead of a whole shelf (the target design's proposal of 2026-11-16 for evidencebook#461, not adopted). `/3` to `/5` keep `agreed_at` (§5.1, §11.2, §12, §14). Under `/4` a counted deal may hold no witnessed time at all; its `agreed_at` is then the holder's own time, and `local_times` counts it (§12 `no_witness_time`). `agreed_at` stays the window key; where a deal has a witnessed time, §11.2 "Agreed no later than witnessed" bounds it from above by its first witnessed time. That check still needs the status openings, so it does not answer this item. |
| SH-14 | The wire form of the whole-shelf handover `/3`'s `counts_recompute` reads (§11.7), as SF-7. Until it is defined, the handover is EBL's form, and a verifier that does not read it reports `counts_recompute` `NOT_CHECKED`. |
| SH-15 | A coverage start earlier than the format switch. EBL lets a reader that checks the old ticks' material against the genesis facts take the shelf log's first entry as the coverage start (its design §4); a `/3` card always carries the switch's month (§11.5), so such a holder's card understates its coverage. |
| SH-16 | A remedy made without a ruling. It counts as remedied (§11.4; evidencebook#482 Q5), and the counterparty's answer is to dispute the row. EBL's row rule carries a remedy only for a `ruled` row; the remedy of an unmet row that is not ruled (§11.2) is the host profile's, read from the holder's own remedy record of the row, such as a refund (SH-2). |
| SH-17 | Closed: the `forum` of a dispute under `/3`. `/3` keeps §5.4's dispute entry and tally, `by_forum` included, and the dispute and ruling records of the deal profile `x-deal-v1` carry a forum (evidencebook#482 Q4). A host profile whose records give no forum cannot fill a `/3` deal entry with a dispute. |
| SH-18 | A check that a transparency service carries one card statement per holder key and anchor (§13.5), so that a holder that registers two cards is caught without comparing envelopes. It needs a defined query of a service by `iss` and `sub` and a rule for several services, and is only as strong as the services a reader asks; a holder can register the other card on a service the reader does not ask. Until it is defined, `card_registered` claims existence at a time only. |
| SH-19 | The outcomes of each role's deals: of the counted deals the holder provided, how many held, did not hold or are undecided, and likewise for those it bought. `/1` to `/5` carry `roles` and `outcomes` as separate tallies over the same counted deals, so unless every counted deal has the same role or the same outcome, a card does not give one role's outcomes and a page cannot show them without the records. Not adopted (2026-11-01, agent-action-capsule#505) until a reader of a card needs them. Adding them is a new token with its own counting table, pack and vectors, never a member added to an existing token (§4; "Instance of the History frame", Pinning). |
| SH-20 | A shop purchase whose shop never states on its rows, under `/5` (§14). §11.3 covers it unchanged: a row the shop owed that has no statement after its due date is `no_statement`, which makes the deal `undecided` unless a row the holder owed makes it `did_not_hold` first; and a row the shop did not meet is read as met, since the card counts whether the holder came through (§11.3), so the shop's own failure never makes the purchase `did_not_hold`. So a holder whose shops do not state on their rows shows those purchases as `undecided` for good, beside the `shop_preauth` count; and a purchase whose final rows are all the shop's, or are the holder's rows met, is `held`, whatever the shop did. Whether a purchase paid up front should be decided by the holder's rows alone, or a shop's silence read some other way, is not decided here: either is a change to a counting rule, so a new token (§14). Left open for the editor (AAC#682 acceptance 3). |

## 11. `standard_history/3`

`standard_history/3` counts the holder's deals in the window its policy sets, as `/2` does, from a
different source: each deal's term rows, read from the holder's shelf log of book facts [SF] as of
the anchor. Its card has `/2`'s members, with the three outcomes counted by §11.3's rules, and four
more: `remedied` and `not_honoured`, how many deals that did not hold the holder remedied and how
many it did not honour a ruling on (§11.4); `not_counted`, the deals not counted by reason (§11.6);
and the coverage start of the shelf log (§11.5). Everything §1 to §9 say of a `/2` card holds of
a `/3` card, `/2`'s rules wherever they name a token, except where this section says otherwise.
`/1` and `/2` are unchanged by it, in every member, value, rule, document and vector.

### 11.1 The anchor and the deals

- **The anchor** is a shelf checkpoint [SF §1] at or after the coverage start (§11.5). The
  holder's stream is its shelf log, and `since` is the year and month of the shelf log's first
  checkpoint, as §4 says of the stream.
- **The deals** are the books whose `book_id` appears in a book fact [SF §3.2] of the shelf log up
  to the anchor and whose status value the host's mapping reads as a deal (SH-2), each at its
  latest book fact up to the anchor. A journal fact [SF §3.3] is no deal, and neither is a book of
  profile `none`. A deal that has not started, whose book holds no agreement, has no deal entry and
  is in no tally.
- **As of the anchor's time.** Each deal's row results (§11.2) and its `disputes` (§5.4) are
  computed as of `T`, the anchor's time, from the status value of its latest fact [SF §4.2]. A deal
  whose book has not changed since its last fact is counted by its rows' dates and `T`, so its
  outcome can change from one anchor to the next with no new fact.
- **One card, one time.** A host reads every record a deal's `disputes` rest on, each dispute
  statement, each withdrawal of one and each record of its resolution, by the test EBL's rule
  applies to every record it reads (SH-11): a record whose time is after `T` does not yet exist, and
  a record with no time exists. So a dispute whose record has a time after `T` is no entry of the
  deal's `disputes`, a withdrawal whose time is after `T` has not withdrawn it, and a resolution
  whose record has a time after `T` is not held. §5.4 then gives each dispute its `outcome` from the
  records held as of `T` alone: a dispute withdrawn by then is `withdrawn`, and one with no
  resolution held by then is `open`. Where the host's mapping chooses one resolution among several,
  such as the first final ruling of the adjudicator the agreement names, it chooses among those held
  as of `T`. A host MUST NOT count in a deal's `disputes` a record that does not exist as of `T`, so
  a card's `disputes` tally and its row results read the same records. A record with no time is read
  as existing by both, so the one time holds for timed records only: an untimed record may have been
  made after `T`. This is a rule on filling the deal entry, as §11.2 "Agreed no later than
  witnessed" is: it changes no member, value list or counting rule, so `/3` and `/4` keep their
  tokens, documents and vectors. A verifier that applies it may report `FAIL` for a card an earlier
  verifier passed: such a card's `disputes` tally holds a record that did not exist as of its own
  anchor.

### 11.2 The deal entry

A `/3` deal entry has `/2`'s members (§5.2), with `amount` OPTIONAL as under `/2`, except:

| Member | Presence | Value | Filled from |
|---|---|---|---|
| `outcome` | absent | | `/3` reads no outcome claim |
| `rows` | REQUIRED | a non-empty array of row results (below) | each term row of the deal, as of `T` |
| `left_out` | OPTIONAL | `"no_witness_time"` | present when the deal's agreement names witnesses and the holder holds no registration time from any of them for the deal's records (EBL `RecordTime`; SH-12) |

A **row result** is `{"owed_by", "status", "value", "remedy", "local"}`:

| Member | Presence | Value |
|---|---|---|
| `owed_by` | REQUIRED | `holder` when the holder owed the row, `counterparty` when the other side did |
| `status` | REQUIRED | one of the ten statuses of EBL's rule, below |
| `value` | exactly when `status` is `waiting`, `uncontested`, `agreed_so_far`, `agreed` or `ruled` | `met` or `not_met`: the value the status carries (for `ruled`, the ruling's) |
| `remedy` | exactly when `status` is `ruled`, or is `agreed_so_far`, `agreed` or `uncontested` with value `not_met` | for `ruled`: `none`, `due`, `made` or `not_honoured`, the remedy the ruling ordered and its state; otherwise `none`, or `made` when the holder's book holds its own remedy of the row, such as a refund, made without a ruling (SH-16) |
| `local` | OPTIONAL | `true` when the result rests on a record that has no time from a witness the agreement names (EBL's rule calls the result local); absent otherwise |

The statuses, as EBL's rule computes them from both sides' statements on the row and its dates
(SH-11): `not_reached` (a date of the row hangs on a record whose time was not known by that
record's latest date), `not_due` (no statement, up to and including the due date), `no_statement`
(no statement after the due date), `waiting` (one side's statement, inside the contest window),
`uncontested` (one side's statement, after the window), `agreed_so_far` (both sides' statements the
same, inside the window), `agreed` (the same, after it), `in_disagreement` (the statements differ,
or the row's recomputed check failed), `in_dispute` (a dispute in time and not withdrawn, or two
conflicting final rulings) and `ruled` (the first final ruling of the adjudicator the agreement
names; its remedy `not_honoured` when the remedy's date passed without one).

A host fills each row result by that rule, from the status value of the deal's latest fact, as of
`T`. It MUST NOT fill a row result it did not compute by the rule, the `remedy` of an unmet row that
is not ruled excepted, which it fills as SH-16 says; and a host that cannot compute a
row's result from what it holds cannot fill the deal's entry, so it cannot answer `/3`: it refuses
with reason `no_such_subject`, as §3 says of `/1`. It never leaves the deal or the row out. A deal is
**counted** under `/3` when it is in the window and neither its `counterparty_class` is
`shop_preauth` nor it carries `left_out`; `in_window.not_counted` counts both kinds of deal, the
`not_counted` tally says which (§11.6), and §5.3's other rules hold unchanged.

**Agreed no later than witnessed.** A deal's **first witnessed time** is the earliest registration
time, from a witness its agreement names, that the holder holds for any of its own records of the
deal (EBL `RecordTime`); the other side's records are not read, since the other side may have
agreed first. When a deal has one, its `agreed_at` MUST NOT be later than it by more than 300
seconds: no witness can have timed a record of an agreement not yet made, and the 300 seconds allow
for the holder's clock, which gives `agreed_at`, running ahead of the witness's. A host whose
records give a later `agreed_at` cannot fill the deal's entry, so it cannot answer `/3` and refuses
with reason `no_such_subject`, as for a row result it cannot compute. A verifier that forms the
deal entries from the whole-shelf handover (§11.7) and holds a deal's first witnessed time checks
it: an entry whose `agreed_at` is later by more than 300 seconds is not well formed, so the counts
cannot be derived from the entries and `counts_recompute` is `FAIL`. A deal with no first witnessed
time is not checked. This is a rule on filling `agreed_at`, as SH-2 leaves the rest of the entry to
the host's mapping; it changes no member, value list or counting rule, so `/3` and `/4` keep their
tokens, documents and vectors. A verifier that applies it may report `FAIL` for a card an earlier
verifier passed: such a card's `agreed_at` contradicts its own witnessed records.

### 11.3 The outcome

A counted deal has one of §5.2's three outcomes, by the first rule in this order that applies:

| Outcome | When |
|---|---|
| `did_not_hold` | a row the holder owed is `ruled` with remedy `not_honoured` |
| `did_not_hold` | a row the holder owed is `agreed`, `uncontested` or `ruled` with value `not_met` |
| `undecided` | a row is `in_disagreement`, `in_dispute` or `no_statement`, or is `waiting` with value `not_met` |
| `did_not_hold` | a row the holder owed is `agreed_so_far` with value `not_met` |
| `undecided` | a row is `not_reached` or `not_due`, or is `waiting` or `agreed_so_far` |
| `held` | every row is `agreed`, `uncontested` or `ruled` with value `met`, or is a row the counterparty owed that has value `not_met` |

- **Only the holder's rows decide `did_not_hold`.** The card counts whether the holder came through
  (§2), so each deal's outcome is decided by the rows the holder owed: a row the counterparty owed
  that is `agreed_so_far`, `agreed`, `uncontested` or `ruled` with value `not_met` is read as if its
  value were `met`, and its remedy is not read. A deal whose only unmet rows are the counterparty's
  has the outcome the holder's own rows give it, `held` once every row is final.
- **A ruling not honoured comes first.** A ruling on a row the holder owed whose remedy's date
  passed without one makes the deal `did_not_hold` whatever its other rows are.
- **A final unmet row comes before a dispute.** A row the holder owed that is final and not met
  makes the deal `did_not_hold` even when another row is in disagreement or dispute, so a holder
  cannot hide a failure it conceded by disputing another row. An unmet row still inside its
  contest window (`agreed_so_far`) can still change, so it comes after those rows.
- **A row not reached.** A `not_reached` row makes the deal `undecided` unless `did_not_hold`
  applies (evidencebook#482 Q12): its date can no longer be set, so it never becomes due, and
  leaving it out would let a holder drop a row from its card by never timing the record the row's
  date hangs on. It comes after `did_not_hold`, so a row never timed cannot hide a row the holder
  did not meet. The target design's text (evidencebook#461 §4.2, "A latest date") left it out.
- **Not yet final.** When no rule before it applies, a deal with a row not yet due or a contest
  window still open is `undecided` until its rows are final; the `disputes` tally (§5.4) carries
  what the outcome does not.

The rules cover every deal: a deal no rule above `held` applies to has only rows that `held` names.

### 11.4 Remedied and not honoured

Two counts say what became of the deals that did not hold; a `did_not_hold` deal is in at most one:

- **`not_honoured`**: it did not hold by the first rule of §11.3, a ruling on a row the holder owed
  whose remedy's date passed without one. The `disputes` tally (§5.4) has no count for this, so the
  card keeps it here.
- **`remedied`**: its **unmet rows**, the rows the holder owed that are `agreed_so_far`, `agreed`,
  `uncontested` or `ruled` with value `not_met`, are one or more and all have remedy `made`, by a
  ruling or without one (SH-16). A deal with an unmet row whose remedy is `none` or `due`, and no
  ruling not honoured, is in neither.

### 11.5 The coverage start

The **coverage start** is the shelf checkpoint that ends the format switch's stamp [SF §3.6]: the
point from which the shelf log carries a fact for every change of every book. The card carries
`coverage_start`, the year and month of that checkpoint's time, `YYYY-MM`, never before `since`.
A shelf log whose first entry document is its marker has a coverage start in the month its facts
began; one migrated from an older form has `since` from its first checkpoint and its coverage start
at the migration.

The card claims nothing complete before the coverage start, whatever `since` says: the books held
at the switch are counted from the genesis facts the switch wrote for them, and what each held
before the switch is the holder's statement, unless a reader checks the tie of a genesis fact to an
older witnessed checkpoint (EBL design §2.7), which this document does not count.

### 11.6 The card

A `/3` card is a JSON object with exactly these members, all REQUIRED:

| Member | Value |
|---|---|
| `derivation` | `"standard_history/3"` |
| `holder_kind`, `controller_class`, `anchor`, `since`, `window`, `policy` | as §4 |
| `coverage_start` | the year and month of the coverage start (§11.5), `YYYY-MM` |
| `in_window` | tally: `of` (deals in the window), `counted`, `not_counted` (§11.2) |
| `not_counted` | tally over the deals in the window not counted: `of`, `shop_preauth` (its `counterparty_class` is `shop_preauth`), `no_witness_time` (any other, so it carries `left_out`) |
| `class_missing` | as §4 |
| `outcomes` | tally over counted deals: `of`, `held`, `did_not_hold`, `undecided` (§11.3) |
| `remedied` | tally: `of` (counted `did_not_hold` deals), `count` (those remedied, §11.4) |
| `not_honoured` | tally: `of` (counted `did_not_hold` deals), `count` (those where the holder did not honour a ruling, §11.4) |
| `local_times` | tally: `of` (counted deals), `count` (counted deals with a row result that is `local`) |
| `bands` | as §4 |
| `unpriced` | as §4 under `/2` |
| `roles`, `happened`, `disputes` | as §4 |

**Denominators.** §4's rules hold as under `/2`: the bands and `unpriced` together partition
`outcomes`, outcome by outcome. Also, `not_counted`'s parts partition its `of`, and its `of` equals
`in_window.not_counted`; `remedied.of` and `not_honoured.of` equal `outcomes.did_not_hold`, and
their two counts together are at most it; `local_times.of` equals `in_window.counted`; and each
`count` is at most its `of`.

No other member is allowed in a `/3` card, at any level. Any change to a member, a value list or a
counting rule of `/3` is a new token, and `/3` stays as it is.

**Example** (members in JCS order):

```json
{"anchor": "<64 hex>", "bands": [{"currency": "USD", "decade": 1, "did_not_hold": 1, "held": 1, "of": 3, "undecided": 1}],
 "class_missing": {"count": 0, "of": 3}, "controller_class": "person_declared", "coverage_start": "2026-11",
 "derivation": "standard_history/3",
 "disputes": {"raised": {"by_forum": {"auto": 0, "external": 0, "network": 0, "of": 0, "rail": 0},
                         "by_outcome": {"against": 0, "for": 0, "no_finding": 0, "of": 0, "open": 0, "split": 0, "withdrawn": 0}, "of": 0},
              "received": {"by_forum": {"auto": 0, "external": 0, "network": 0, "of": 0, "rail": 0},
                           "by_outcome": {"against": 0, "for": 0, "no_finding": 0, "of": 0, "open": 0, "split": 0, "withdrawn": 0}, "of": 0}},
 "happened": {"no_record": 0, "of": 3, "receipt_only": 1, "stamped_by_both": 2}, "holder_kind": "person",
 "in_window": {"counted": 3, "not_counted": 1, "of": 4}, "local_times": {"count": 0, "of": 3},
 "not_counted": {"no_witness_time": 0, "of": 1, "shop_preauth": 1}, "not_honoured": {"count": 0, "of": 1},
 "outcomes": {"did_not_hold": 1, "held": 1, "of": 3, "undecided": 1},
 "policy": "<64 hex>", "remedied": {"count": 0, "of": 1}, "roles": {"bought": 1, "of": 3, "provided": 2},
 "since": "2026-03", "unpriced": {"did_not_hold": 0, "held": 0, "of": 0, "undecided": 0},
 "window": {"months": 3}}
```

### 11.7 Card properties

A verifier reports §6's six properties of a `/3` card, with these changes:

- **`card_form`** checks §11.6's members and values. `coverage_start` is `YYYY-MM` in ASCII digits
  and not before `since`. A `/3` card answering a `/1` or `/2` request, or a `/1` or `/2` card
  answering a `/3` request, fails `card_form`.
- **`denominator`** checks §11.6 "Denominators".
- **`as_of`** also checks that `coverage_start` is the year and month of the coverage start's
  time, and that this time is not after the anchor's (§11.1); it needs that time beside the
  anchor's and the first checkpoint's.
- **`counts_recompute`** checks every count against the count §11 derives, over the card's own
  window, from the deal entries of every deal of the shelf log at the anchor, shown complete. For
  `/3`, complete is shown by the whole-shelf handover (EBL design §2.7; SH-14), not by §6's
  Bundles: every shelf log entry up to the anchor, recomputing the anchor; every entry document
  after the marker, hashing to its entry; each book fact's status opening verifying against its
  commitment [SF §4.1]; each book checkpoint hashing to its fact; and the chain of each book's facts
  unbroken. A handover that passes these checks enumerates the books the anchor commits, so §6's
  coverage (b) and SH-10 do not arise for `/3`. The verifier forms each deal entry from the latest
  fact's status opening by the host's mapping (SH-2) and the row rule (§11.2), its rows and its
  `disputes` as of the anchor's time (§11.1), and reports which mapping it applied; with none, or
  without the handover, or when the handover fails a check, `counts_recompute` is `NOT_CHECKED`. A
  book the card leaves out, or a book counted that the handover does not hold, makes the counts
  differ: `FAIL`. A deal entry
  whose `agreed_at` is later than the deal's first witnessed time by more than §11.2's allowance,
  where the handover gives that time, makes the result `FAIL` even when every count is equal
  (§11.2 "Agreed no later than witnessed").

The properties that may be `NOT_CHECKED` are `window_from_policy`, `as_of` and `counts_recompute`,
as under `/1` and `/2`.

**Unknown format.** A verifier that does not implement `/3`, given a `/3` card, reports its
`derivation` as unknown, checks no property of it and shows none of its counts: never `PASS`. A
`/3` verifier given a `/1` or `/2` card checks it as §6 says, under the token the request named.

### 11.8 What a verifier shows

For a standard `/3` card, §6 "What a verifier shows" holds, with these additions:

- **Remedied and not honoured.** `remedied.count` and `not_honoured.count`, each of its `of`, beside
  the `did_not_hold` count.
- **Why not counted.** `not_counted`'s two parts, each with its `of`, beside `in_window.not_counted`.
- **The coverage start.** That the counts are complete from `coverage_start` on, and that before it
  they are the deals the holder carried into its shelf log at the switch (§11.5).
- **The level reached.** Whether the counts were recomputed (`counts_recompute` `PASS`) or are the
  holder's statement, and, separately, whether the anchor was witnessed (`anchor_witnessed` `PASS`
  with a registration time) or not. A card whose anchor has no passing Receipt is shown as
  **unwitnessed**: a shelf with no witness is a supported default, and its card is still a standard
  card. A card neither recomputed nor witnessed is shown as checked for its form only. A Receipt
  says nothing of the counts (§6 "The witness line"): "witnessed" is said of the anchor only, never
  of the deals' rows.
- **Local results.** `local_times.count` of `local_times.of`: how many counted deals have a row whose
  result rests on a record no named witness timed, shown beside the level reached, whether or not
  the anchor is witnessed. Such a row is never shown as witnessed.

**The outcome bar.** As §6. Neither `remedied` nor `not_honoured` is drawn as a segment of it.

### 11.9 Security and privacy considerations

§9 holds for `/3`, and:

- **Remedied and not honoured.** These counts say more about the deals that did not hold than `/2`
  does. With few counted deals, a recipient who knows one such deal can learn whether the holder
  remedied it or did not honour a ruling on it. The window and the bands remain the holder's control, through the policy.
- **A second date.** `coverage_start` is a year and month, as `since` is: it shows when the holder
  moved its shelf to book facts, and nothing of any deal.
- **The holder's levers.** Marking a deal `left_out` takes it out of every count but `in_window`, as
  `shop_preauth` does; the card counts it in `in_window.not_counted` and, apart from shop
  purchases, in `not_counted.no_witness_time`, so a reader sees how many it left out. A holder can
  bring that
  about by naming only a witness that never registers its checkpoints (SH-12). Never stating on a row
  leaves it `no_statement` after its due date, so `undecided`, never `held`.
- **Differencing.** As §9. A holder key that serves Standard Histories under
  `inference-service-history/0`, `/1` or `/2` MUST NOT serve a `standard_history/3` card. This is this document's
  own rule, since ISH §6.1 item 8 names only `/1` and `/2`; its reason is ISH's: two cards at
  consecutive anchors could be subtracted to isolate one exchange the periods protect (HF §4.8).
- **No grading.** As §9: the outcomes are counts, never a rate, and a verifier ranks no holder by them.

### 11.10 Vectors

`vectors/standard-history-v0/vectors-3.json` holds the `/3` cases, each naming its token in
`inputs.derivation`: a card over deals of every outcome, with a final unmet row that a row in
dispute does not hide, an unmet row still in its contest window behind a row waiting on a statement
of not met, a ruling the holder did not honour that comes before `undecided`, a row not reached (`undecided`, and after `did_not_hold`), a deal where only the
counterparty failed (`held`), a remedy made
without a ruling, rows that rest on untimed records, a deal left out without a witness time, a shop
purchase that also carries `left_out` (counted as `shop_preauth`), two unpriced deals and two bands;
the same deals at a later anchor, where a deal with no new fact moves from `undecided` to `held`;
and negatives each failing the property named: a deal counted `did_not_hold` where `undecided`
applies first, a row in dispute hiding a final unmet row, a ruling not honoured counted `undecided`, the deal where only the counterparty
failed counted `did_not_hold`, a row not reached left out, a row not reached hiding an unmet row, a
ruling not honoured left out of `not_honoured`, a deal left out counted, the deals with local
results left out of `local_times`, a remedy made without a ruling not counted as remedied, and the
deals not counted tallied under the wrong reason (each `counts_recompute`); `remedied` and
`not_honoured` tallies whose `of` is not `outcomes.did_not_hold`, counts of the two that together
exceed it, and a `not_counted` tally whose `of` is not `in_window.not_counted` (`denominator`); `outcomes` and a band counted by five lines, a card
without `coverage_start` and a `coverage_start` before `since` (`card_form`); a `coverage_start`
that is not the coverage start's month and an anchor before the coverage start (`as_of`); and a
`/2` card answering a `/3` request and the reverse (`card_form`).

## 12. `standard_history/4`

`standard_history/4` is `/3` with one counting rule changed: it leaves no deal out for want of a
witness time. A deal whose records hold no time from a witness its agreement names, and a deal
whose agreement names no witness, are counted like any other deal, and the card discloses them in
`local_times`, whatever their rows say. Everything §11 says of `/3` holds of `/4`, `/3`'s rules
wherever they name a token, except:

- **The deal entry** (§11.2) has no `left_out` member, and has this one:

  | Member | Presence | Value | Filled from |
  |---|---|---|---|
  | `no_witness_time` | OPTIONAL | `true` | present exactly when the deal's agreement names no witness, or names witnesses and the holder holds no registration time from any of them for any of the deal's records (EBL `RecordTime`); absent otherwise |

  A deal is **counted** under `/4` when it is in the window and its `counterparty_class` is not
  `shop_preauth`, as §5.3 says of `/1` and `/2`, and `in_window.not_counted` counts the deals in
  the window of that class. A host never leaves a deal out because no named witness timed its
  records, or because its agreement names none. Such a deal's outcome is §11.3's, from its rows as
  EBL's rule computes them; a row that rests on none of its records, such as a row with no
  statement on it, is not `local` (§11.2), which is why the deal entry carries `no_witness_time`.
- **`local_times`** (§11.6) counts, among the counted deals, those with a row result that is
  `local` or that carry `no_witness_time`. So an agreement followed by silence, whose rows hold no
  statement, is in `local_times.count` as well as in `outcomes.undecided`.
- **The card** (§11.6) has the members of a `/3` card except `not_counted`: with one reason left,
  that tally would repeat `in_window.not_counted`. Its `derivation` is `"standard_history/4"`.
  §11.6 "Denominators" holds without its rule for `not_counted`. No other member is allowed in a
  `/4` card, at any level. Any change to a member, a value list or a counting rule of `/4` is a new
  token, and `/4` stays as it is.
- **The window** stays keyed by `agreed_at` (§5.1; SH-13). For a deal with no witnessed time that
  is the holder's own time, as it is the holder's statement for every deal (§5.2), and the deal is
  in `local_times.count`.
- **Card properties** (§11.7): `card_form` checks this section's members. A `/4` card answering a
  `/1`, `/2` or `/3` request, or a `/1`, `/2` or `/3` card answering a `/4` request, fails
  `card_form`. `counts_recompute` derives the counts by this section's rule. A verifier that does
  not implement `/4`, given a `/4` card, reports its `derivation` as unknown, checks no property of
  it and shows none of its counts: never `PASS`.
- **What a verifier shows** (§11.8): there is no "Why not counted" line, since every deal not
  counted is a shop purchase paid up front. "Local results" shows `local_times.count` of
  `local_times.of`: the counted deals with a row that rests on a record no named witness timed,
  and the deals with no witnessed time at all.
- **The holder's levers** (§11.9): `left_out` is not one. A holder that names only a witness that
  never registers its checkpoints, or names none, takes no deal out of the counts: the deal is
  counted, and shown in `local_times`.
- **Differencing** (§11.9): a holder key that serves Standard Histories under
  `inference-service-history/0`, `/1` or `/2` MUST NOT serve a `standard_history/4` card either, for §11.9's
  reason.
- **Documents.** The counting table `spec/history-frame/standard-history-4-table.json`, digest
  `38406ce224eaff3088759f07c0ec06fe63577bad742a60fdc86f6b5b7dec6bea`, and the wording pack
  `spec/history-frame/standard-history-4-pack.json`, digest
  `b3c8273673decfaeb38945f5c90a3b99b0ac633a0a291c3acd2cc4e6703bc930`. They are `/3`'s with `no_witness_time` in place of
  `left_out` in the deal entry, the `not_counted` input list, the `not_counted` card member and
  tally, and the string `deals.not_counted.reasons` removed, and the string `deals.local_times`
  naming the deals with no witnessed time.

`/1`, `/2` and `/3` are unchanged by this section, in every member, value, rule, document and
vector. A holder that answers `/3` still leaves out a deal as §11.2 says; a requester that wants
such deals counted names `/5` or a later revision.

### 12.1 Vectors

`vectors/standard-history-v0/vectors-4.json` holds the `/4` cases, each naming its token in
`inputs.derivation`: `/3`'s shelf with three deals that carry `no_witness_time`, each counted and in
`local_times`: one whose agreement names a witness and whose records hold no time from it, one
whose agreement names no witness, and an agreement followed by silence, whose rows hold no statement
and are not `local`; the shop purchase alone not counted; checked with all the material, without
the deal entries and with nothing beside it. Negatives, each failing the property named: those three
deals left out as `/3` would leave them out, and the silent deal left out of `local_times` (each
`counts_recompute`); a `/4` card carrying `not_counted`, a `/3` card answering a `/4` request and
the reverse (`card_form`).

## 13. Registering a card

A holder MAY register a card on a transparency service [SCITT] and carry the service's Receipt
beside the card. Registration is opt-in: this document names no transparency service, and a card
that is not registered is a card like any other. It applies to a card under every token
(`standard_history/1` to `/5`) and changes no card, member, counting rule, card property, counting
table, wording pack or vector of §1 to §12 or §14.

**What it shows.** A card statement with a passing Receipt (below) shows that the holder key stated
exactly these card bytes no later than the Receipt's registration time, and that a transparency
service the relying party accepts entered that statement in its log. A passing Receipt with no
registration time shows only that the service logged the statement, not by when. It shows
existence at a time, and nothing else:

- it does not show that the counts are right: that is `counts_recompute` (§6);
- it does not show that the card is under the anchor. `anchor_inclusion` checks the artifact
  against the holder's own anchor [IP §6.2]; a Receipt proves inclusion in the service's log, and
  a card is derived at the anchor, never an entry under it. `anchor_inclusion` stays
  `NOT_CHECKED` for a registered card (§3 "Inclusion");
- it does not show that the holder registered, or showed anyone, no other card. A holder can
  register two cards, on one service or on two. That two requesters were given the same card for
  one anchor is `caller_invariance` over their envelopes [IP §7.2], which needs both envelopes,
  not a Receipt.

### 13.1 The card statement

A **card statement** is a SCITT Signed Statement about one card, with its Receipts attached: a
Transparent Statement [SCITT]. Its octets are one COSE_Sign1 (RFC 9052) in this one form:

- CBOR tag 18 around an array of four items: `protected`, `unprotected`, `payload` and
  `signature`;
- `protected`, a non-empty byte string holding a map with `alg` (1) EdDSA (-8) and CWT_Claims
  (15, RFC 9597), and optionally `kid` (4) as a byte string, `content_type` (3) as a text string,
  and labels below -65536 (private use) with any value. It carries no other label, so no `crit`
  (2). CWT_Claims is a map that carries `iss` (1), the holder key identifier [IP §5.2] as a text
  string, and `sub` (2), the anchor the card is as of, the card's `anchor` (§4), as a text string,
  as a Signed Statement requires [SCITT]; it MAY carry other claims, which this document does not
  read but which fall under the encoding rule below like every other item;
- `payload`, attached: the 32 octets of SHA-256 over the card octets, the envelope's
  `artifact_digest` [IP §6.2] as raw octets. The statement is made over the card's digest, never
  over the card, as a Capsule ID's registration statement is made over the Capsule ID
  (`draft-mih-scitt-agent-action-capsule` "Registration and Receipts");
- `unprotected`, a map with exactly one label, `receipts` (394) [SCITT], whose value is an array of
  one to 16 byte strings, each the octets of one Receipt (§13.2);
- `signature`, 64 octets: Ed25519 by the holder key over the `Signature1` Sig_structure with the
  protected header, an empty external AAD and the payload (RFC 9052 §4.4).

The COSE_Sign1 and its protected header are each decoded under the receipt encoding rule of IP
§6.2.2, with the outer tag 18 as the one tag allowed. A Receipt in `receipts` is a byte string
there, and is decoded on its own (§13.2). A card statement is at most 10,485,760 octets.

The **statement entry** E of a card statement is the 32 octets of SHA-256 over its Sig_structure,
the octets its signature covers. `receipts` is not in it, so a holder adds a Receipt to a card
statement without changing E or the signature.

### 13.2 The Receipt

Each Receipt in a card statement's `receipts` is a COSE Receipt in the one form of IP §6.2.2,
with one difference: its leaf entry is the statement entry E (§13.1), not an anchor digest. The
leaf hash is SHA-256(0x00 || E), and the root is rebuilt from it as RFC 9162 §2.1.3.2 says. A
service that logged the statement in any other form, such as the card octets or the card digest,
logged other octets, and its Receipt does not cover this statement.

**What the relying party must trust.** Its transparency policy lists the transparency services it
accepts, in the form of IP §6.2.2's witness policy: each with a name and the public keys it signs
Receipts under. A relying party SHOULD list only services it holds independent of the holder: a
service the holder operates confers nothing, as a witness the producer operates confers no
witnessed status [IP §6.2.2]. This document does not decide which services those are.

### 13.3 `card_registered`

**Carriage.** A card statement travels beside the card, as the anchor's witness Receipts do (§3
"Inclusion"), and how it travels is the host's. It is never an entry of the envelope's
`verification`: nothing in the answer signs it, and it changes neither the card's bytes nor the
envelope. A card statement authenticates itself, so a holder can add one after the card was sent,
and one statement can never take away what another shows.

**Check procedure for one card statement.** Steps run in order, and the first that yields a status
decides:

1. If the octets are not of the form of §13.1: `FAIL`.
2. If `payload` is not SHA-256 over the card octets, `iss` is not the envelope's `responder`, or
   `sub` is not the envelope's `anchor.digest`: `FAIL`. The statement is about another card, or by
   another key. The check reads the card only as octets; that its `anchor` equals the envelope's
   is `as_of` (§6).
3. If the signature does not verify under the holder key, the envelope's `responder` [IP §5.2],
   strictly as IP §6.2.2 step 3 verifies EdDSA: `FAIL`. A verifier that cannot run Ed25519
   reports `NOT_CHECKED`.
4. Run IP §6.2.2's check procedure on each Receipt in `receipts`, in order, with the leaf entry E
   and the relying party's transparency policy. If one or more pass: `PASS`, with the
   **registration time** and the **service** of the passing Receipt chosen as IP §6.2.2 chooses
   the witnessed time and the witness: the earliest registration time, that Receipt's service, the
   first received of two with that time, and with no time the first passing Receipt's service.
5. If one or more Receipts fail: `FAIL`. Otherwise: `NOT_CHECKED`.

**`card_registered`.** Over every card statement received beside one card:

- `NOT_PRESENT` when there is none;
- otherwise `PASS` when one or more statements pass, `FAIL` when none passes and one or more fail,
  and `NOT_CHECKED` otherwise.

The report names, for each statement, its status, and when it passed, its service and its
registration time; and for the card, the registration time and the service, chosen over the
passing statements as step 4 chooses over Receipts. A verifier never pairs one Receipt's time with
another Receipt's service. A statement that fails takes nothing from one that passes, and a `FAIL`
is no finding against the card or the holder: anyone can place octets beside a card.

`card_registered` is not a card property (§6): it is not in any token's counting table, it is never
a reason a card is or is not a standard card, and it never changes an envelope property or an IP
§8 status. It is reported beside the card properties, as `anchor_witnessed` is.

### 13.4 What a verifier shows

A verifier that got `card_registered` `PASS` for a standard card MAY say that the holder registered
this card with the service named, as the relying party's policy names it, at the registration time,
or with no time when the passing Receipt has none. It MUST NOT say or imply that the service checked,
saw or confirmed the counts, the deals or the anchor, or that this is the holder's only card. It
shows `anchor_inclusion` `NOT_CHECKED` as for any card (§6). Registration is not a level of §11.8
"The level reached": it never makes a card witnessed, never changes "unwitnessed" or "checked for
its form only", and is shown beside the level reached, not as part of it. With a `card_registered` other than
`PASS`, it MAY say that a card statement came with the card and did not pass, or say nothing about
registration; it MUST NOT say the card was registered.

### 13.5 Security and privacy considerations

- **Existence, not uniqueness.** A passing statement shows the card existed by a time. A holder that
  registers two cards for one anchor, or shows each of two requesters a different card with its own
  Receipt, is not caught by `card_registered`; today only comparing the cards themselves catches it,
  as `caller_invariance` does (§13 "What it shows"). A check that a service carries one card per
  holder and anchor is SH-18.
- **What the service learns.** `iss` and `sub` are in the protected header, so the service, and
  anyone who reads its log, learns which holder key registered a card for which anchor, when, and
  how many statements that key registered for each anchor. The log is append-only: a holder cannot
  withdraw a registration, or the link it makes between its key and the anchor. The statement carries the card's
  digest, not the card. A digest does not hide a card from a party that can guess it: a party that holds the
  anchor, the policy digest and `since` can test guesses of the counts against it, because the
  counts of a small card are few. A holder registers knowing that, and registers only on a service
  whose published policy it accepts.
- **No registration is no finding.** Registration is opt-in (this section). A verifier shows a card
  with `card_registered` `NOT_PRESENT` as it shows any card, and never as a defect of the card or the
  holder.

### 13.6 Vectors

`vectors/card-registration-v0/` holds card statements beside a card of
`vectors/standard-history-v0/` and the expected `card_registered` report. Positive: a statement
with an EdDSA Receipt with and without a registration time, with an ES256 Receipt, with a passing
Receipt after a failing one, with two passing Receipts, with a protected header over 64 KiB, and
a passing statement beside a failing one. `NOT_PRESENT` and `NOT_CHECKED`: no statement, and a transparency policy that lists no key of
the Receipt's type. Aggregation: a statement not checked beside a passing one and beside a failing
one, and a statement with one Receipt not checked and one failing. Negative (MUST reject, `FAIL`): a statement over another card, a statement
signed by another key, an `iss` of another key, a `sub` of another anchor, a tampered statement
signature, a Receipt over the card digest instead of the statement entry, a Receipt by an unlisted
service, and departures from the one form: an untagged COSE_Sign1, another tag, a 63-octet
signature, a text `kid`, an integer content type, CWT_Claims that is not a map, a byte-string `iss`
or `sub`, a Receipt that is not a byte string, `alg` ES256, a `crit`, a
`payload_hash_alg`, no CWT_Claims, no `iss` or no `sub`, a payload that is not 32 octets, a
detached payload, an unprotected label besides `receipts`, no Receipt and 17 Receipts.

## 14. `standard_history/5`

`standard_history/5` is `/4` with one counting rule changed: it counts every deal in the window,
whatever its `counterparty_class`. A shop purchase paid up front (`shop_preauth`, §7) is counted
like any other deal, in `outcomes`, `bands` or `unpriced`, `roles`, `happened`, `disputes` (raised
and received), `remedied`, `not_honoured` and `local_times`, by the rules those members follow for
any deal, and the card says how many of the counted deals were such purchases. Everything §12 says
of `/4` holds of `/5`, `/4`'s rules wherever they name a token, except:

- **Counted.** A deal is **counted** under `/5` when it is in the window. `counterparty_class` no
  longer takes a deal out of any count: it stays a deal member, filled and read as §7 says, and a
  deal without it is in `class_missing.count` as before. The deal entry is `/4`'s (§12), so it has
  no `left_out` member and may carry `no_witness_time`, and its `agreed_at` is bounded by §11.2
  "Agreed no later than witnessed", a shop purchase's included, with §11.7's `counts_recompute`
  `FAIL` for an entry that breaks it. Its row results and its `disputes` are read as of `T` by
  §11.1 "One card, one time", a shop purchase's included: a dispute, withdrawal or resolution
  whose record has a time after `T` does not yet exist, a record with no time exists (§11.1), and
  `counts_recompute` forms the disputes the same way.
- **The outcome** of a counted deal, a shop purchase included, is §11.3's, from its rows, by the
  same rules as any other deal; the rules are unchanged (SH-20).
- **The card** has the members of a `/4` card and one more, all REQUIRED:

  | Member | Value |
  |---|---|
  | `shop_preauth` | tally: `of` (counted deals), `count` (counted deals whose `counterparty_class` is `shop_preauth`) |

  Its `derivation` is `"standard_history/5"`. `in_window` keeps its three members, so that every
  token states its deals in the window in the same member, and `in_window.not_counted` is 0 on
  every `/5` card. No other member is allowed in a `/5` card, at any level. Any change to a member,
  a value list or a counting rule of `/5` is a new token, and `/5` stays as it is.
- **Denominators** (§11.6, as §12 holds them), and also: `in_window.not_counted` is 0, so
  `in_window.counted` equals `in_window.of`; `shop_preauth.of` equals `in_window.counted`; and
  `shop_preauth.count` and `class_missing.count` together are at most `in_window.counted`, since a
  deal whose class is `shop_preauth` carries a class. A card that leaves the shop purchases out as
  `/4` does, with `in_window.not_counted` above 0, fails `denominator`, which reads the card
  alone (§6).
- **Card properties** (§11.7, as §12 holds them): `card_form` checks this section's members. A `/5`
  card answering a `/1` to `/4` request, or a `/1` to `/4` card answering a `/5` request, fails
  `card_form`. `counts_recompute` derives the counts by this section's rule. A verifier that does
  not implement `/5`, given a `/5` card, reports its `derivation` as unknown, checks no property of
  it and shows none of its counts: never `PASS`.
- **What a verifier shows** (§11.8, as §12 holds it): that the counts cover every deal in the
  stated window, in place of how many deals in it were not counted; and `shop_preauth.count` of
  `shop_preauth.of`, how many counted deals were shop purchases paid up front, beside the outcomes.
  It shows that count as the recording party's statement of how the deal was paid (§7), never as
  checked by anyone else, and never as a grade of the holder or of those deals.
- **The holder's levers** (§9, §11.9): marking a deal `shop_preauth` is not one. It takes the deal
  out of no count, and moves it only into `shop_preauth.count`. A holder that leaves the class off
  a deal moves it into `class_missing.count` instead, which a verifier shows too.
- **Differencing** (§11.9): a holder key that serves Standard Histories under
  `inference-service-history/0`, `/1` or `/2` MUST NOT serve a `standard_history/5` card either, for
  §11.9's reason.
- **Documents.** The counting table `spec/history-frame/standard-history-5-table.json`, digest
  `caa99362eedaf6b326540074aef49f5fb5b1772bc57f6293cdd4d08e9695f767`, and the wording pack
  `spec/history-frame/standard-history-5-pack.json`, digest
  `012162aa88de462f70e2448c6f058c34e2f0b4fd960fc70d4f28a73b4798ff1a`. They are `/4`'s with the card
  member and tally `shop_preauth` added after `local_times`; in the pack, the string
  `deals.not_counted` removed, the string `counts.cover` saying that the counts cover every deal in
  the window, and the string `deals.shop_preauth` added.

`/1` to `/4` are unchanged by this section, in every member, value, rule, document and vector. A
holder that answers `/4` still leaves a shop purchase paid up front out of every count but
`in_window`; a requester that wants such purchases counted names `/5`.

**Example** (members in JCS order): the card of §14.1's positive vector, `shop-purchases-counted`,
with its two digests elided. Its two shop purchases are in `outcomes` (one `held`, one
`undecided`), in the USD band of decade 1, in `roles.bought`, in `happened.receipt_only`, and in
`disputes`: the one the holder raised in `raised` (forum `rail`, `open`), the one the shop raised
in `received`; and `shop_preauth.count` is 2.

```json
{"anchor": "<64 hex>", "bands": [{"currency": "BTC", "decade": -7, "did_not_hold": 1, "held": 0, "of": 1, "undecided": 0},
           {"currency": "EUR", "decade": 0, "did_not_hold": 1, "held": 0, "of": 1, "undecided": 0},
           {"currency": "EUR", "decade": 1, "did_not_hold": 1, "held": 0, "of": 1, "undecided": 0},
           {"currency": "USD", "decade": null, "did_not_hold": 0, "held": 0, "of": 1, "undecided": 1},
           {"currency": "USD", "decade": 0, "did_not_hold": 0, "held": 1, "of": 1, "undecided": 0},
           {"currency": "USD", "decade": 1, "did_not_hold": 1, "held": 2, "of": 6, "undecided": 3},
           {"currency": "USD", "decade": 2, "did_not_hold": 1, "held": 0, "of": 2, "undecided": 1},
           {"currency": "USD", "decade": 3, "did_not_hold": 0, "held": 0, "of": 1, "undecided": 1}],
 "class_missing": {"count": 1, "of": 16}, "controller_class": "person_declared", "coverage_start": "2026-04",
 "derivation": "standard_history/5",
 "disputes": {"raised": {"by_forum": {"auto": 0, "external": 0, "network": 0, "of": 2, "rail": 2},
                         "by_outcome": {"against": 0, "for": 1, "no_finding": 0, "of": 2, "open": 1, "split": 0, "withdrawn": 0}, "of": 2},
              "received": {"by_forum": {"auto": 0, "external": 1, "network": 1, "of": 3, "rail": 1},
                           "by_outcome": {"against": 1, "for": 0, "no_finding": 0, "of": 3, "open": 2, "split": 0, "withdrawn": 0}, "of": 3}},
 "happened": {"no_record": 4, "of": 16, "receipt_only": 7, "stamped_by_both": 5}, "holder_kind": "person",
 "in_window": {"counted": 16, "not_counted": 0, "of": 16}, "local_times": {"count": 5, "of": 16},
 "not_honoured": {"count": 1, "of": 5}, "outcomes": {"did_not_hold": 5, "held": 4, "of": 16, "undecided": 7},
 "policy": "<64 hex>", "remedied": {"count": 1, "of": 5}, "roles": {"bought": 7, "of": 16, "provided": 9},
 "shop_preauth": {"count": 2, "of": 16}, "since": "2026-03",
 "unpriced": {"did_not_hold": 0, "held": 1, "of": 2, "undecided": 1}, "window": {"months": 3}}
```

**Why a new token.** `/4` fixes its counting rules (§12: "Any change to a member, a value list or a
counting rule of `/4` is a new token"), and HF §5.4 pins its documents' bytes. Counting the shop
purchases changes a counting rule and adds a member, so it cannot be made to `/4` in place.

### 14.1 Vectors

`vectors/standard-history-v0/vectors-5.json` holds the `/5` cases, each naming its token in
`inputs.derivation`: `/4`'s shelf and a second shop purchase, so two deals of the class
`shop_preauth`, each counted: deal-312, `held`, with a dispute the shop raised (a `received`
dispute), and deal-317, `undecided` because the shop's row is in dispute, with an open dispute the
holder raised through the payment rail (a `raised` dispute, forum `rail`); checked with all the
material, without the deal entries and with nothing beside it. Negatives, each failing the property
named: the two shop purchases left out of the window altogether, the holder's dispute on deal-317
left out of `disputes.raised`, and the two shop purchases counted but not in `shop_preauth.count`
(each `counts_recompute`); the two shop purchases left out as `/4` leaves them out, a
`shop_preauth` tally over another `of` than the counted deals, and `shop_preauth.count` and
`class_missing.count` together above the counted deals (each `denominator`); a `/4` card answering
a `/5` request and the reverse (`card_form`).

## 15. `standard_history/6`

`standard_history/6` is `/5` with counts added that say of what kind the counted deals' events
were: the holder's returns and who recorded each, its condition claims and how many it lost, its
deliveries as a seller and who confirmed them, and the rows whose kind the deal does not state. Each is a tally beside the total it is part of; none is a bare total (§2).
Everything §14 says of `/5` holds of `/6`, `/5`'s rules wherever they name a token, except where
this section says otherwise. `/1` to `/5` are unchanged by it, in every member, value, rule,
document and vector.

Where it applies, `/6` takes the place of `/5` as the commerce card: a holder that serves it
answers a `/5` request with a `/5` card as before, and a requester that wants the counts by kind
names `/6`.

### 15.1 What the records give

`/6` reads two things from a deal's records that `/1` to `/5` do not. A host profile states
where each comes from (SH-2); for x-deal-v1 they are:

- **The row's kind.** A term row MAY carry `kind`, one of `delivery`, `condition`, `warranty`,
  `payment` or `other`: what the row is about, stated in the offer and fixed at agreement with the
  rest of the row. A row without it is of kind `not_stated`, which the card counts (§15.3).
- **Returns.** A return is an act on the deal it returns from, recorded after the agreement and
  changing nothing the agreement fixed. In x-deal-v1 only the buyer records a return, a `perform`
  with `act` `return_used` or `return_unused` (the condition it states) in its deal book, and only
  the seller records its receipt, a `perform` with `act` `return_received_used` or
  `return_received_unused` (the condition it found) in its own. Each record carries the deal's id,
  so both books hold the return on the original deal.
- **Pairing.** Whichever side records second names the record it answers in the `perform`'s
  `answers`, by its record id (as `seen` names a record): a receipt names the buyer's return it
  confirms, or a return names the seller's receipt it follows. A record pairs with the record its
  `answers` names when that record is the other side's return or receipt on the deal and carries
  no `answers` itself; when two records name the same one, the first in their book's order pairs
  with it and the other has no partner. So a record that answers another is never claimed by a
  record that names it: when receipt R1 names return A and return B then names R1, R1 pairs with
  A and B has no partner. Each pair is one return, whichever side recorded first. A return or a
  receipt with no partner is a return recorded by that side alone. One return counts once only
  when the second record names the first: when each side records before it holds the other's
  record, or the second leaves `answers` off, the one return shows as one `buyer_only` and one
  `seller_only`. Pairs never form by position, so a return the seller never received leaves
  every later pair as it is.

### 15.2 The deal entry

A `/6` deal entry is `/5`'s (§14) with this member added:

| Member | Presence | Value | Filled from |
|---|---|---|---|
| `returns` | REQUIRED | an array, possibly empty, of return results (below). Results that have a record of the holder's side come first, each at that record's place in the holder's book. Results the other side recorded alone follow, in that side's book's order. The order is not a timeline: `at` gives each result's time | the deal's returns and receipts held as of `T` (§11.1 "One card, one time"): a record whose time is after `T` does not yet exist, and is in no pair |

A **row result** (§11.2) has two more members, both REQUIRED:

| Member | Value |
|---|---|
| `kind` | the row's kind (§15.1): `delivery`, `condition`, `warranty`, `payment`, `other` or `not_stated` |
| `stated_by` | `none`, `holder`, `counterparty` or `both`: whose statements the row's status rests on, as EBL's rule reads them as of `T` (the sides of the statements it compares). It is `none` for `not_due` and `no_statement`, `holder` or `counterparty` for `waiting` and `uncontested`, and `both` for `agreed_so_far` and `agreed` |

A **dispute** (§5.4) has one more member, REQUIRED: `row_kind`, the kind of the row it is about.

A **return result** is `{"at", "recorded_by", "condition"}`:

| Member | Value |
|---|---|
| `at` | the earliest time among its records, as §11.1 reads a record's time; `null` when none of them has a time |
| `recorded_by` | `both` for a pair, `buyer` or `seller` for a record with no partner |
| `condition` | `used` when every record of it states `used`, `unused` when every one states `unused`, and `differs` when the two sides state different conditions |

A deal entry is carried for every deal the holder holds whose agreement or any return is in the
window: a deal agreed before the window and returned inside it is carried for its returns, and is
in no other count.

### 15.3 The card

A `/6` card has the members of a `/5` card and four more, all REQUIRED:

| Member | Value |
|---|---|
| `returns` | tally over the return results whose `at` is in the window (§5.1, read as `agreed_at` is), of the deals whose `role` is `bought`, counted or not: `of`, `both`, `buyer_only`, `seller_only`, `used_both`, `condition_differs` |
| `condition_claims` | tally over the disputes of counted deals with `side` `raised` and `row_kind` `condition`: `of`, `lost` (those whose `outcome` is `against`) |
| `deliveries` | tally over the rows of kind `delivery` that the holder owed, of the counted deals whose `role` is `provided`: `of`, `confirmed_by_buyer`, `seller_only`, `other` |
| `kind_not_stated` | tally over the rows of the counted deals: `of`, `count` (those of kind `not_stated`) |

- **A return's window** is the return's own time, not its deal's `agreed_at`. A return result with
  `at` `null` is in the window, as a record with no time exists (§11.1). `local_times` stays a
  count of deals from their rows and `no_witness_time` (§11.6, §12): a return without a time does not put its deal in
  it.
- **`used_both`** counts the returns in `returns.of` with `recorded_by` `both` and `condition`
  `used`: both sides' records state the item came back used. A return one side recorded alone is
  in `buyer_only` or `seller_only` whatever condition it states, and never in `used_both`, so one
  side cannot add a used return to the other's card by itself; a pair whose sides state different
  conditions is `differs`, and not in `used_both` either.
- **`condition_differs`** counts the returns in `returns.of` with `recorded_by` `both` and
  `condition` `differs`: the seller's record states another condition than the buyer's. A buyer
  that always states `unused` never reaches `used_both`, and `condition_differs` shows each time
  the seller found otherwise.
- **`deliveries`.** A row is `confirmed_by_buyer` when its status is `agreed` or `agreed_so_far`
  with value `met`; `seller_only` when its status is `waiting` or `uncontested` with value `met`
  and `stated_by` `holder`; and `other` in every other case: a statement of the buyer's alone,
  statements that differ, a dispute, a ruling, a value `not_met`, no statement, or a row not due
  or not reached.
- **`kind_not_stated`** shows the rows the by-kind counts cannot read: a delivery row agreed
  without a kind is in `kind_not_stated.count`, not in `deliveries`, and a dispute on it is not
  in `condition_claims`.
- **Deliveries and `happened`.** `happened` (§5.5) is one value per deal, over every counted deal
  in either role: whether the holder's book holds the other party's half of the whole deal.
  `deliveries` is per row, over the delivery rows the holder owed as a seller: whether the buyer
  stated that this delivery was met. A deal can be `stamped_by_both` while its delivery row is
  `seller_only`: the buyer's half of the agreement is held, but the buyer never stated on the
  delivery.
- **Disputes lost** are `/5`'s `disputes.raised.by_outcome.against` and
  `disputes.received.by_outcome.against` (§5.4), unchanged.

Its `derivation` is `"standard_history/6"`. No other member is allowed in a `/6` card, at any
level. Any change to a member, a value list or a counting rule of `/6` is a new token, and `/6`
stays as it is.

**Denominators** (§14, as it holds them), and also: `returns`'s `both`, `buyer_only` and
`seller_only` partition its `of`, and `used_both` and `condition_differs` together are at most
`returns.both`;
`condition_claims.lost` is at most its `of`, and its `of` is at most `disputes.raised.of`;
`deliveries`'s three parts partition its `of`; `kind_not_stated.count` is at most its `of`.

**Card properties** (§11.7, as §14 holds them): `card_form` checks this section's members. A `/6`
card answering a `/1` to `/5` request, or a `/1` to `/5` card answering a `/6` request, fails
`card_form`. `counts_recompute` derives the counts by this section's rule from the deal entries,
whose row results carry `kind` and `stated_by` and whose disputes carry `row_kind`. A verifier
that does not implement `/6`, given a `/6` card, reports its `derivation` as unknown, checks no
property of it and shows none of its counts: never `PASS`.

**What a verifier shows** (§11.8, as §14 holds it), each count beside its total and as the
records state it, never as a grade of the holder: its returns in the window, how many both sides
recorded and how many only the buyer or only the seller did, how many both sides recorded as
used, and how many the two sides recorded in different conditions; its condition claims and how many it lost; of its deliveries as a seller, how many the
buyer confirmed, how many only the seller stated, and how many are neither (`deliveries.other`);
and how many rows of the counted deals state no kind. A return or a row kind is the recording sides' statement; a verifier never says
anyone else checked it.

**The holder's levers** (§9, §11.9): a row's kind is fixed in the offer both sides agreed to, so
the holder cannot move a row between kinds afterwards. A row agreed without a kind is out of
`deliveries` and `condition_claims`, and in `kind_not_stated.count`, which a verifier shows. A
buyer that states `unused` where the seller found the item used does not reach `used_both`, and
the pair is in `condition_differs`, which a verifier shows. A buyer that does not record a
return, or does not keep the seller's record of it, shows fewer returns, or shows one as
`buyer_only`; and a side that records its return or receipt without naming the other side's
shows one return as one `buyer_only` and one `seller_only`. The card alone does not reveal that;
the other side's own record of the deal does.

**Differencing** (§11.9): a holder key that serves Standard Histories under
`inference-service-history/0`, `/1` or `/2` MUST NOT serve a `standard_history/6` card either.

**Documents.** The counting table `spec/history-frame/standard-history-6-table.json` and the
wording pack `spec/history-frame/standard-history-6-pack.json`, with their digests, are `/5`'s
with the deal entry's and row result's new members, the dispute's `row_kind`, the return result,
the card members and tallies `returns`, `condition_claims`, `deliveries` and
`kind_not_stated` added after `shop_preauth`, and the units `returns` and `rows` added after
`deals` and `disputes`, as those tallies count return results and row results; and in the pack the strings `deals.returns`,
`deals.returns.used_both`, `deals.returns.condition_differs`, `deals.condition_claims`, `deals.deliveries` and
`deals.kind_not_stated` added.

**Why a new token.** `/5` fixes its members and counting rules (§14), and HF §5.4 pins its
documents' bytes. Adding members, and counting returns by their own time, cannot be made to `/5`
in place.

### 15.4 Vectors

`testdata/standard-history-v0/vectors-6.json` holds the `/6` cases, each naming its token in
`inputs.derivation`: `/5`'s shelf with row kinds added, a holder that both bought and provided; a
return recorded by both sides as used, one recorded by both with the sides' conditions differing
(`differs`, in `condition_differs`), one recorded by the buyer only, and one by the seller only stating used (in
`seller_only`, not in `used_both`); two returns then two receipts on one deal, each receipt
naming its return (two pairs, both in `used_both`); a return the seller never received followed
by a used return the seller's receipt names (one `buyer_only`, one pair in `used_both`); a
receipt recorded before the buyer's return, which names it (one pair, one return); a return and
a receipt each recorded before its side held the other's, neither naming the other (one
`buyer_only` and one `seller_only`); a return in
the window of a deal agreed before it; a pair whose earlier record is before the window and its
later one inside it (out of the window); a delivery row with no kind (in `kind_not_stated`, not
in `deliveries`); a condition claim the holder raised and lost beside a payment
dispute on the same deal and a condition claim the other side raised; deliveries confirmed by the
buyer, stated by the seller alone, stated by the buyer alone, in disagreement, with no statement,
and with both sides stating `not_met`; a return whose records hold no time (in the window, its deal
not put in `local_times`). Negatives, each failing the property named: a receipt
counted as a second return, both receipts paired with the second return, the unreceived return
and the used one paired by position (one `differs` and one `buyer_only`, no `used_both`), the
return and receipt that name neither counted as one pair, a seller-only used
return counted in `used_both`, a kind-less delivery row counted in `deliveries`, and a seller-only
delivery counted as confirmed (each `counts_recompute`); `returns` parts that do not partition its
`of`, and `used_both` with `condition_differs` above `returns.both` (each `denominator`); a `/5` card answering a `/6` request and the reverse (`card_form`).

## 16. `standard_history/7`

`standard_history/7` is `/6` with one counting rule changed: each dispute that has a ruling is
counted as **provisional** or **final**, as of the card's time `T`, and the card counts the two
apart. A ruling that is not yet final is a ruling a challenge can still change; counting it beside
final rulings would let a reader take it as decided. The split is a tally beside the total it is
part of (§2): each dispute is counted once, and the parts still add up to the dispute tally's `of`.
Everything §15 says of `/6` holds of `/7`, `/6`'s rules wherever they name a token, except where
this section says otherwise. `/1` to `/6` are unchanged by it, in every member, value, rule,
document and vector.

Where it applies, `/7` takes the place of `/6` as the commerce card: a holder that serves it
answers a `/6` request with a `/6` card as before, and a requester that wants rulings counted as
provisional or final names `/7`.

### 16.1 What the records give

`/7` reads one thing from a dispute's records that `/1` to `/6` do not: its **finality** as of
`T` (§11.1 "One card, one time"). A host profile states where each part comes from (SH-2); this
section states what the card means by it. A dispute whose `outcome` (§5.4) is `for`, `against`,
`split` or `no_finding` is resolved by a ruling, and the ruling is:

- **provisional** when, as of `T`, any of these holds: `T` is at or before the ruling's
  `challenge_by`; a challenge to the ruling was made at or before its `challenge_by` and no
  decision on that challenge is held as of `T`, even if `T` is after `challenge_by` (with several
  challenges made in time, one undecided challenge is enough); or the ruling
  is not marked final. A ruling marked final but still inside `challenge_by` is therefore
  provisional: the mark alone is not enough.
- **final** otherwise: the ruling is marked final, and either it has no `challenge_by`, or `T` is
  after its `challenge_by` and every challenge made in time, if any, has been decided as of `T`. A ruling marked final with no `challenge_by` has no derived challenge
  window and is final.

A challenge made after `challenge_by` does not make a ruling provisional. A challenge decision
whose record has a time after `T` does not yet exist (§11.1), so a ruling challenged in time and
decided only after `T` is provisional as of `T`. The ruling is the one the host's mapping chooses
for the dispute as of `T`, and a dispute with `outcome` `open` or `withdrawn` has no ruling.

One host profile adds a condition: in x-deal-v1, with a backup referee named, a ruling is final only when
it is also the ruling that counts (PROFILE, "One ruling counts").

### 16.2 The dispute and the card

A `/7` dispute (§5.4, §15.2) has one more member, REQUIRED: `finality`, one of `provisional`,
`final` or `none`. It is `none` exactly when the dispute's `outcome` is `open` or `withdrawn`, and
`provisional` or `final` exactly when the outcome is `for`, `against`, `split` or `no_finding`,
read by §16.1. A `/7` entry whose dispute has no `finality`, an unknown one, or one that does not
fit its `outcome`, is the caller's error and no count is derived from it.

A `/7` card is `/6`'s, with `disputes.raised.by_outcome` and `disputes.received.by_outcome`
changed. Each has the members `of`, `open`, `withdrawn` and, for each of `for`, `against`,
`split` and `no_finding`, a `<outcome>_provisional` and a `<outcome>_final`: ten parts and `of`.
`open` and `withdrawn` are not split. A dispute is counted once in `by_outcome`: under `open` or
`withdrawn` by its outcome, and otherwise under `<outcome>_<finality>`. The ten parts add up to
`of`, and `of` is the side's dispute count (§5.4), as before. `by_forum` is as in `/6`. There is
no other new card member, and no separate count of provisional rulings: a count apart from
`by_outcome` would let a reader take the provisional rulings it leaves in `by_outcome` as decided.

### 16.3 Counts that read a ruling

- **`condition_claims.lost`** (§15.3) counts the disputes of counted deals with `side` `raised`,
  `row_kind` `condition` and `outcome` `against` whose `finality` is `final`. A claim the holder
  raised and lost provisionally is in `condition_claims.of` and in
  `disputes.raised.by_outcome.against_provisional`, and not in `lost`: a loss a challenge can still
  change is not yet a loss. `condition_claims.of` is `/6`'s.
- **Disputes lost.** §15.3's "disputes lost" (`/5`'s `disputes.<side>.by_outcome.against`) is read
  under `/7` as `against_final`, and what is not yet lost as `against_provisional`: a verifier
  shows the two apart, never their sum as a loss.
- **A deal's own result** (`outcomes`, §11.3) is unchanged: whether a provisional ruling holds
  back a deal's `held` or `did_not_hold` is not decided here, and is a change to a counting rule,
  so a new token (§15).

Its `derivation` is `"standard_history/7"`. No other member is allowed in a `/7` card, at any
level. Any change to a member, a value list or a counting rule of `/7` is a new token, and `/7`
stays as it is.

**Denominators** (§15, as it holds them), and also: each side's `by_outcome` parts partition its
`of`, and `by_outcome.of` and `by_forum.of` equal the side's `of`; and `condition_claims.lost` is at
most `disputes.raised.by_outcome.against_final`.

**Card properties** (§11.7, as §15 holds them): `card_form` checks this section's members and
value lists, with `by_outcome` as §16.2 gives it. A `/7` card answering a `/1` to `/6` request, or
a `/1` to `/6` card answering a `/7` request, fails `card_form`. `counts_recompute` derives the
counts by this section's rule from the deal entries, whose disputes carry `finality`. A verifier
that does not implement `/7`, given a `/7` card, reports its `derivation` as unknown, checks no
property of it and shows none of its counts: never `PASS`.

**What a verifier shows** (§11.8, as §15 holds it), and also: each dispute count by outcome beside
its total, split into those whose ruling is final and those whose ruling is not yet final, never
a provisional ruling as decided; and the condition claims it lost as the final losses only. A
ruling's finality is as of the card's time, and a verifier says so.

**The holder's levers** (§9, §11.9): a ruling's finality is read as of `T` from the records, so a
holder cannot make a ruling final by serving the card sooner or later than the records allow: a
card of an earlier `T` shows the ruling as provisional, and one of a later `T` shows it final once
`challenge_by` has passed unchallenged. A holder that does not keep the challenge record shows a
challenged ruling as final; the other side's own record of the dispute shows the challenge.

**Differencing** (§11.9): a holder key that serves Standard Histories under
`inference-service-history/0`, `/1` or `/2` MUST NOT serve a `standard_history/7` card either.

**Documents.** The counting table `spec/history-frame/standard-history-7-table.json` and the
wording pack `spec/history-frame/standard-history-7-pack.json`, with their digests, are `/6`'s
with the dispute's `finality` added to `dispute_entry` and its value list `finality` to the inputs,
`by_outcome`'s parts replaced by §16.2's, and in the pack the string `deals.disputes.provisional`
added and the string `deals.condition_claims` reworded to count final losses.

**Why a new token.** `/6` fixes its members and counting rules (§15), and HF §5.4 pins its
documents' bytes. Splitting `by_outcome` and changing what `lost` counts cannot be made to `/6` in
place.

### 16.4 Vectors

`testdata/standard-history-v0/vectors-7.json` holds the `/7` cases, each naming its token in
`inputs.derivation`: `/6`'s shelf with each dispute's `finality`, a ruling still provisional and
one final, a holder's lost condition claim still provisional (not in `lost`), the same loss final
(in `lost`), a split ruling final, a no-finding ruling provisional and a withdrawn dispute (not
split), and the card checked without the deal entries and with nothing beside it.
`testdata/standard-history-v0/finality-7.json` holds the cases of §16.1: a ruling's mark, its
`challenge_by`, a challenge and its decision, and the card's time, giving `provisional` or `final`
(the card's time before, at and after `challenge_by`; a challenge made in time and undecided, and
then decided; several challenges, one of them undecided; a decision after the card's time; a challenge after `challenge_by`; a ruling not
marked final; a ruling with no `challenge_by`). A card checks only the `finality` an entry states,
so these cases test the rule a host's mapping applies, as the reference function `Finality` (Go)
and `finality` (Python). Negatives, each failing the property named: a provisional ruling counted as
final and a final loss left out of `lost` (each `counts_recompute`); `by_outcome` parts that
do not add up to `of`, and `lost` above `against_final` (each `denominator`); a `/6` `by_outcome` in a `/7` card, and a `/6` card
answering a `/7` request and the reverse (`card_form`).

## 17. `standard_history/8`

`standard_history/8` is `/7` with two tallies added, both about the holder as a seller: the
disputes buyers raised on its sales that are **still unanswered as of the card's time, with the
response window passed or no witnessed time to measure it from** (a late answer counts as an
answer), beside those still waiting for an
answer, and its sales by the **forum classes their agreements name**. A
buyer choosing a seller reads both: a seller that leaves disputes unanswered, and one whose deals name no forum, leave a buyer with less recourse. Everything
§16 says of `/7` holds of `/8`, `/7`'s rules wherever they name a token, except where this section
says otherwise. `/1` to `/7` are unchanged by it, in every member, value, rule, document and vector.

Where it applies, `/8` takes the place of `/7` as the commerce card: a holder that serves it answers
a `/7` request with a `/7` card as before, and a requester that wants the two seller tallies names
`/8`.

### 17.1 What the records give: an answer and its window

`/8` reads one thing from a dispute's records that `/1` to `/7` do not: its **answer** as of `T`
(§11.1). A host profile states where it comes from (SH-2).

**A valid answer.** A dispute is answered when, as of `T`, the holder of the side that did not raise
it holds a valid answer to it: a record of that side that names the dispute and states the disputed
row. In the deal profile `x-deal-v1` the answer is the existing `statement` record (PROFILE.md,
"statement"): signed by the side that did not raise the dispute, whose `names` names the dispute by
its record digest, carrying at least one statement and each of them on the disputed row. There is
no separate answer record. A statement by the side that raised the dispute, one on another row, or
one with no statement is not an answer. An answer whose record has a time after `T` does not yet
exist (§11.1); an answer with no time exists, as any record with no time does under §11.1.

**The response window.** The side that did not raise a dispute has a response window to answer it
(Steven's ruling of 11-04: "response window 72 hours"; "silence past the window is recorded
absence"). It runs from the dispute's time for 72 hours, unless the deal's sealed agreement states
another response window, which then applies. `x-deal-v1` states none, so its window is 72 hours. A
dispute with no time gives no start to measure the window from. It counts as `unanswered` until a
valid answer is held, so that leaving out a witness never hides an unanswered dispute.

**The answer.** A `/8` dispute (§5.4, §15.2, §16.2) has one more member, REQUIRED: `answer`, one
of:

- `answered`: a valid answer is held as of `T`, whenever it was made. A late answer, made after the
  window passed but at or before `T`, is an answer.
- `waiting`: no valid answer is held as of `T`, and the window has not passed at `T`.
- `unanswered`: no valid answer is held as of `T`, and the window passed at or before `T`, or the
  dispute has no time.
- `withdrawn`: the dispute was withdrawn within its window, before any answer. Only a dispute whose
  `outcome` is `withdrawn` has it; one withdrawn after its window passed with no answer is
  `unanswered`, and one answered before it was withdrawn is `answered`. A withdrawn dispute is never
  `waiting`.

A dispute has an answer whatever its outcome otherwise: a dispute ruled or still open may be any of
the first three.

### 17.2 The deal entry: forum classes

A `/8` deal entry (§11.2, §15.2) has one more member, REQUIRED: `forums`, the forum classes the
deal's sealed agreement names for resolving a dispute, each one of §5.4's classes `auto`,
`network`, `rail` and `external`, sorted, each at most once; an empty array when the agreement names
none. It is a class, never a forum's identifier: the card says what kind of recourse a deal
agreed, not which forum. A seller's published policy is not read: `forums` is what the deal's own
agreement names. An entry whose `forums` is missing, not an array, unsorted, repeats a class, or
holds anything but a class, or whose dispute has no `answer` of §17.1's values, `withdrawn` for a
dispute not withdrawn, or `waiting` for a withdrawn one, is the caller's error and no count is
derived from it.

### 17.3 The card

A `/8` card is `/7`'s with two members added, both REQUIRED, each a tally beside the total it is
part of (§2), both over the counted deals whose `role` is `provided` (the holder's sales, as
`deliveries`, §15.3):

- **`unanswered`** is `{"of", "count", "waiting"}`: `of` is the number of disputes with `side`
  `received` of those deals, `count` the number of them whose `answer` is `unanswered`, and
  `waiting` the number whose `answer` is `waiting`. An answered dispute, and one withdrawn within
  its window, is in neither part, so the parts do not partition `of`. A dispute received on a deal
  the holder bought is in no part of it.
- **`agreed_forums`** is `{"of", "none", "auto", "network", "rail", "external"}`: `of` is the
  number of those deals, `none` the number whose `forums` is empty, and each class the number whose
  `forums` names it. A deal naming several classes is counted under each, so the classes do not
  partition `of`: they count deals, not disputes, and a deal is in `none` or in at least one
  class.

`disputes`, and its `by_forum` (the forum of each dispute, §5.4), are `/7`'s: `agreed_forums` is
what the agreements name, `by_forum` where disputes went, and a verifier never shows one as the
other.

Its `derivation` is `"standard_history/8"`. No other member is allowed in a `/8` card, at any
level. Any change to a member, a value list or a counting rule of `/8` is a new token, and `/8`
stays as it is.

**Denominators** (§16, as it holds them), and also: `unanswered.count` plus `unanswered.waiting` is
at most `unanswered.of`, which is at most `disputes.received.of`, and `unanswered.of` is 0 when `roles.provided` is 0;
`agreed_forums.of` equals `roles.provided`; `agreed_forums.none` is at most `of`; each class is at
most `of - none`; and the classes add up to at least `of - none`.

**Card properties** (§11.7, as §16 holds them): `card_form` checks this section's members. A `/8`
card answering a `/1` to `/7` request, or a `/1` to `/7` card answering a `/8` request, fails
`card_form`. `counts_recompute` derives the two tallies by this section's rule from the deal
entries, whose disputes carry `answer` and which carry `forums`. A verifier that does not
implement `/8`, given a `/8` card, reports its `derivation` as unknown, checks no property of it and
shows none of its counts: never `PASS`.

**What a verifier shows** (§11.8, as §16 holds it), and also: the disputes buyers raised on the
holder's sales still unanswered as of the card's time, with the response window passed or no
witnessed time to measure it from, and those
not answered yet with the window still open, beside their total; and the holder's sales by the forums their
agreements name (how many name none, and how many name each class), beside their total, apart
from the disputes by forum. An answer is as of the card's time, and a verifier says so.

**The holder's levers** (§9, §11.9): an answer is read as of `T` from the records, and an answer
whose record has a time after `T` does not count. An answer with no time counts on the holder's
word (§11.1), as any untimed record does. The card shows that the holder holds an answer, not that
the answer reached the buyer. A holder that does not
keep a dispute received shows fewer disputes; the buyer's own record of the dispute shows it, as
§11.9 says of any record left out. `forums` is read from the sealed agreement both sides signed, so
the holder cannot change it after the deal.

**Differencing** (§11.9): a holder key that serves Standard Histories under
`inference-service-history/0`, `/1` or `/2` MUST NOT serve a `standard_history/8` card either.

**Documents.** The counting table `spec/history-frame/standard-history-8-table.json` and the
wording pack `spec/history-frame/standard-history-8-pack.json`, with their digests, are `/7`'s with
`forums` added to `deal_entry`, `answer` to `dispute_entry`, the value lists `forum_class` and
`answer` to the inputs, the two tallies to the card members and tallies, and in the pack the
strings `deals.unanswered`, `deals.unanswered.waiting` and `deals.agreed_forums` added.

**Why a new token.** `/7` fixes its members (§16), and HF §5.4 pins its documents' bytes. Adding
two tallies cannot be made to `/7` in place.

### 17.4 Vectors

`testdata/standard-history-v0/vectors-8.json` holds the `/8` cases, each naming its token in
`inputs.derivation`: `/7`'s shelf with each dispute's `answer` and each deal's `forums`, a dispute
received on a sale and answered before the card's time, one answered only after it with its window
passed (`unanswered`), the same dispute answered late but before the card's time (`answered`), the
same dispute with its window still open at the card's time (`waiting`), a dispute withdrawn within
its window (in neither part), one withdrawn only after its window passed with no answer
(`unanswered`), one answered and then withdrawn (`answered`), disputes received on purchases (in no part), a sale with a raised
dispute and two received ones, sales naming no forum, one class and two classes, a holder that only
bought (both tallies empty), and the card checked without the deal entries and with nothing beside
it. Negatives, each failing the property named: a dispute received on a purchase counted in
`unanswered`, a dispute answered after the card's time counted as answered, a waiting dispute
counted as unanswered, a dispute withdrawn within its window counted, one withdrawn after its window
passed unanswered left out, a raised dispute counted,
a sale's disputes counted once, a purchase's forum class counted, and a sale's two classes counted
as none (each `counts_recompute`); the classes adding up to fewer than the sales naming one, a
class above them, `agreed_forums.of` other than `roles.provided`, `unanswered.count` above its
`of`, `unanswered`'s parts adding up to more than its `of`, `unanswered.of` above the disputes
received, and disputes in `unanswered` with no sale (each `denominator`); `agreed_forums` without
`none`, and a `/7` card answering a `/8` request and the reverse (`card_form`). Which statement is a
valid answer and when a window has passed (§17.1) are the host mapping's tests, as §16.1's finality
is: a card checks only the `answer` an entry states, so the window's edges (a `T` just inside it and
just past it) are `waiting` and `unanswered` entries here.

## 18. `standard_history/9`

`standard_history/9` is `/8` (§17) with three things added, each about what supports a count: the
card says its counts are **self reported**; a holder that declares itself a business says so; and
such a card tallies its deals with a payment by whether a **record from neither party** shows each
payment settled. Everything §17 says of `/8` holds of `/9`, `/8`'s rules wherever they name a
token, except where this section says otherwise. `/1` to `/8` are unchanged by it, in every
member, value, rule, document and vector.

Where it applies, `/9` takes the place of `/8` as the commerce card: a holder that serves it
answers a `/8` request with a `/8` card as before, and a requester that wants these members names
`/9`.

### 18.1 The label

A `/9` card has one more member, REQUIRED: `counts_label`, whose only value is `"self_reported"`
(the label of `inference-service-history-profile-v0.md` §7.1). It covers every count on the card.
A verifier or page that shows any count, a single one included, shows the label with it. It does
not replace what a count says of itself: `happened.stamped_by_both` remains the holder's statement
that it holds the other half, which a reader of the card has not checked.

A deal entry, where entries are handed over (§6), MAY be shown as `peer_confirmed` only when every
condition of that profile's §7.2 holds: the holder's half verifies under the holder key; the other
half verifies under a key the relying party accepts, not the holder's; both carry one join
reference; the holder's half cites the other half by its digest; and the two roles are opposite.
`stamped_by_both` alone is never `peer_confirmed`. `x-deal-v1`'s counterparty check covers the
key, the deal, the offer and the role, and no citation of the other half by digest, so an
`x-deal-v1` entry that passes only that check is `self_reported`. No card and no entry under `/9`
is `corroborated`.

### 18.2 What the records give: a settlement

A payment row is **settled outside** only by a check of a record that neither party made, whose
result the holder's book holds as of the card's time (§11.1 "One card, one time"): a check report
recorded after the anchor changes no earlier card. A host profile states which checks qualify and
where their reports are (SH-2). A qualifying check shows that the payment was executed by a party
outside the deal; an executed payment alone is not enough. The holder's host MUST also find that
the settlement pays the payee and the amount the deal agreed, and that the deal's own records name
it. In `x-deal-v1` deals the one qualifying check today is the x402 settlement check
`settlement_onchain`. An object signed by the business that sells is the seller's own record, not
an outside one.

**The deal entry.** Each row result (§15.2) of a `/9` deal entry has one more member, REQUIRED:
`settlement`, `null`, or 64 lowercase hex: the SHA-256 of the JCS form of
`{"asset", "network", "nonce", "payer"}` of the settlement that passed for this row, `nonce` the
authorization's nonce. It is `null` for a row whose `kind` is not `payment` and for a payment row
with no passing settlement.

**One settlement, one row.** When more than one payment row names the same `settlement`, it
supports exactly one of them: the row of the deal with the earliest `agreed_at`, then the lowest
`deal`, by code point, then the first such row in that deal's order. The rule runs over every deal
entry the holder's stream holds at the anchor, counted or not, so a deal leaving the window never
passes its settlement to another. A row that does not get its settlement is as one with none.

A settlement the holder's records do not name is not found: the card covers what the holder's book
holds as of its time, not activity outside it.

### 18.3 The card

A `/9` card is `/8`'s with `counts_label` added, and, for a business holder, two members more:

- **`holder_business`**, whose only value is `"declared"`: the holder's own declaration that it is
  a business, as its host's holder setting states it. It is not a verified identity. It goes only
  with `holder_kind` `"node"`; a card with `holder_kind` `"person"` MUST NOT carry it. A node
  holder is not a business unless it says so.
- **`outside_payment`**, REQUIRED with `holder_business` and absent without it:
  `{"of", "settled_outside", "no_outside_record"}`, over the counted deals that have at least one
  row of kind `payment`, whatever the holder's role. A deal is in `settled_outside` only when
  every one of its payment rows is supported by its own settlement (§18.2), and otherwise in
  `no_outside_record`.

`holder_kind` keeps §4's two values, so a business holder still answers a `/1` to `/8` request. A
holder sets its kind once: a business whose holder is set to `person` cannot declare itself one,
and a new holder set to `node` starts a new History.

Its `derivation` is `"standard_history/9"`. No other member is allowed in a `/9` card, at any
level. Any change to a member, a value list or a counting rule of `/9` is a new token, and `/9`
stays as it is.

**Denominators** (§17, as it holds them), and also: `outside_payment`'s `settled_outside` and
`no_outside_record` partition its `of`, which is at most `outcomes.of`.

**Card properties** (§11.7, as §17 holds them): `card_form` checks this section's members, the
`person` card carrying `holder_business` and `outside_payment` without `holder_business` or the
reverse among what it fails. A `/9` card answering a `/1` to `/8` request, or a `/1` to `/8` card
answering a `/9` request, fails `card_form`. `counts_recompute` derives `outside_payment` by
§18.2's rule from the deal entries. An entry's `settlement` is the holder's host's reading of a
check report: a verifier that is handed entries and not the reports they rest on reports
`counts_recompute` as `NOT_CHECKED` for a card with `outside_payment`, never `PASS`. A verifier
that does not implement `/9`, given a `/9` card, reports its `derivation` as unknown, checks no
property of it and shows none of its counts: never `PASS`.

**What a verifier shows** (§11.8, as §17 holds it), and also: that every count is self reported;
that a business holder declared itself one; and its deals with a payment that an outside record
shows settled, and those with no outside record, beside their total. No outside record is never
shown as a failed payment or as a finding against the holder.

**Differencing** (§11.9): a holder key that serves Standard Histories under
`inference-service-history/0`, `/1` or `/2` MUST NOT serve a `standard_history/9` card either.

**Referee verdicts** are not a member of `/9`. A ruling on a deal's dispute is already counted in
`disputes` (§16); no other verdict record for a deal exists to count.

**Documents.** The counting table `spec/history-frame/standard-history-9-table.json` and the
wording pack `spec/history-frame/standard-history-9-pack.json`, with their digests, are `/8`'s with
`settlement` added to `row_result`, `counts_label`, `holder_business` and `outside_payment` to the
card members, the tally `outside_payment`, and in the pack the strings `deals.self_reported`,
`deals.holder_business` and `deals.outside_payment` added.

**Why a new token.** `/8` fixes its members (§17), and HF §5.4 pins its documents' bytes.

### 18.4 Vectors

`testdata/standard-history-v0/vectors-9.json` holds the `/9` cases, each naming its token in
`inputs.derivation`: `/8`'s shelf with each payment row's `settlement`, as a card with the label
alone and as a business holder's card. A case's `inputs.settlement_reports` lists the settlements
whose check reports are handed over with the deal entries; `counts_recompute` of a card with
`outside_payment` is `NOT_CHECKED` when an entry names one that is not listed. Positives: every
payment row settled, one settlement named by two rows of a deal, the reports withheld, and the
card checked with nothing beside it. Negatives, each failing the property named: a deal with one
of two payments settled counted as settled, one settlement counted for two deals, for a deal
outside the window and another inside it, or for two rows (each `counts_recompute`);
`outside_payment`'s parts not adding up, and its total above the counted deals (each
`denominator`); `counts_label` missing or other, `holder_business` on a `person` card or with
another value, `holder_business` without `outside_payment` and the reverse, and a `/8` card
answering a `/9` request and the reverse (`card_form`). Which check qualifies and when it was
recorded (§18.2) are the host mapping's tests.

## 19. `standard_history/10` (proposed): what a card covers

**Status of this section.** Proposed text (actionstate#3567). Nothing reads or writes `/10`, it has
no vectors, and no code is to be written for it before the product owner approves this text.

A holder may keep one store per counterparty, each with its own record key, checkpoint key, shelf
log and operator name, so that two counterparties comparing their records find no value in common.
A card counted from one such store then says less than a reader may assume, and a card counted
from all of them ties them together. `/10` is `/9` (§18) with what the card covers said on it, and
with a form over several stores. Everything §18 says of `/9` holds of `/10`, `/9`'s rules wherever
they name a token, except where this section says otherwise. `/1` to `/9` are unchanged by it.

The holder chooses which of the two forms a party gets. Without a person's yes, the answer is
always `this_store`: a request made under §3 is answered with a `this_store` card or refused, as
§3 says. An `all_stores` card is not an answer to such a request, which carries `expected_pin` and
cannot name a checkpoint not yet cut (§19.2). The holder hands it over outside the request (§19.4),
and the reader is shown the card's time and decides itself whether that is recent enough. It is made only on the
person's yes for that counterparty and that card; a holder never reuses one made on an earlier yes.
The answering store cuts a checkpoint of its own for it, so it never shares an anchor with a
`this_store` card or with another `all_stores` card, and `caller_invariance` (§3, §13; IP §7.2) is
unchanged.

A holder that asks a person puts it so, with the counterparty's name for `{seller}`:

> Show {seller} your record with all your sellers, or only your record with {seller}?

and, under the choice of all:

> {seller} then gets a key for each of your other sellers and sees how many there are. If it
> compares records with one of them, both can tell you are the same buyer. This cannot be taken
> back.

### 19.1 The members

A `/10` card has `/9`'s members and these:

| Member | Value |
|---|---|
| `covers` | REQUIRED: `"this_store"` or `"all_stores"` |
| `anchor_time` | REQUIRED: the time of the checkpoint `anchor` names, in the form of the entries' `anchor_time` |
| `stores` | REQUIRED with `all_stores`, absent with `this_store`: an array of one entry for every other store counted, sorted by `key_id`, with no `key_id` twice and not the card's own. It may be empty |

An entry of `stores` is `{"key_id", "shelf_log_id", "checkpoint_key", "anchor", "anchor_time",
"since", "coverage_start", "signature"}`: the store's signer key id (64 lowercase hex, its Ed25519
public key); its shelf log's id (a string, as the log names itself) and checkpoint public key (64
lowercase hex); the checkpoint of that
log that its deals are counted as of (64 lowercase hex) and that checkpoint's time; the store's own
`since` (§4) and `coverage_start` (§11.5); and the signature of `key_id` (128 lowercase hex).

### 19.2 Counting

- **`this_store`**: the counts are over the deals of the answering store alone. Deals the holder
  had with the same counterparty in another store are not in them.
- **`all_stores`**: the counts are over the deals of the answering store as of `anchor` and of
  each entry's store as of its `anchor`, together. Each listed store's checkpoint is cut for this
  card, and the answering store's after all of them: the card's time `T` is its `anchor_time`,
  every entry's `anchor_time` is at or before `T` and no more than one hour before it, and a record
  that is not under its store's `anchor` is not counted. Each store's deal entries are formed as of
  that store's own anchor time, exactly as a card of that store alone would form them (§11.1 "One
  card, one time", and every rule that reads a time, such as whether a dispute is unanswered), so
  no count reads a time at which the store's records were not yet read. So no record made after `T`
  is counted, and no store is counted as of a state more than an hour old. §5 and the rules of the later revisions apply
  to the union as to one stream: one window, taken from the answering store's policy, whose digest
  is `policy`; one time of the card; "one settlement, one row" (§18.2) across all the stores. A
  deal is in one store: two entries with one `deal` make `counts_recompute` `FAIL`.
- `anchor` stays the answering store's. The card's `since` and `coverage_start` are the latest of
  the answering store's and the entries': the card never claims to cover all stores from a date
  before one of them began.

### 19.3 The signatures

Each entry's `signature` is Ed25519, by the entry's key, over the bytes
`standard_history/10 store` `0x0A`, then the answering store's signer key id (64 ASCII hex), then
`0x0A`, then the JCS form of the card with every entry's `signature` member removed. So each
store's key signs the same card for the same answering key (with its Ed25519 signer, also where it
seals its records with ML-DSA): a key signs for the whole list and for
the counts, an entry cannot be moved to another card, and another key cannot send the card on as
its own. A `this_store` card is
then signed and anchored as any card is, by the answering store, and an `all_stores` card is
anchored so and handed over as §19.4 says.

### 19.4 Handing over an `all_stores` card

There is no request, so there is no IP envelope. The holder hands over:

- the card's octets, the UTF-8 of its JCS form;
- the answering store's signer key, and its Ed25519 signature over the bytes
  `standard_history/10 card` `0x0A` followed by the card's octets;
- the answering store's checkpoint that `anchor` names, its checkpoint public key and its shelf
  log's id.

How these travel is the host's. Where §1 to §18 read a card's envelope, a verifier reads for an
`all_stores` card: the signer key as the `responder`, this signature as the envelope's signature,
and the card's `anchor` as the envelope's `anchor.digest`. The envelope properties that compare a
request (`request_binding`, `subject_binding`) are `NOT_CHECKED`.

A verifier shows the counts of an `all_stores` card only when all of these hold, none of which needs
another store's material; otherwise it shows none of them:

- the signature verifies under the signer key;
- the signer key is one the reader trusts for this holder, decided as `responder_trust` is for an
  envelope. A key that only the handover itself supplies is not trusted by that;
- the handed checkpoint verifies under its public key and log id, its digest is `anchor` and its
  time is `anchor_time`. An anchor's witness Receipts and a
card statement (§13) travel beside it as beside any card.

### 19.5 What a verifier reports and shows

- `card_form` includes §19.1.
- `as_of` (§6) also requires, when the verifier holds the checkpoint `anchor` names, that
  `anchor_time` is that checkpoint's time, for either form. A page shows `anchor_time` as the card's
  time, and as the holder's statement where `as_of` is `NOT_CHECKED`.
- A new property, `stores_signed`, only for `all_stores`: every entry's signature verifies under
  that entry's `key_id` over §19.3's bytes, which include the key that signed the card. It needs
  the card and its signer's key.
- A new property, `stores_as_of`, only for `all_stores`: every entry's `anchor_time` is the time
  of the checkpoint `anchor` names, verified under the entry's `checkpoint_key` and `shelf_log_id`,
  and lies within §19.2's hour of the card's `anchor_time`. `NOT_CHECKED` without those
  checkpoints.
  A `FAIL` of either property means the card is not a standard card.
- `as_of` (§6, §11.7) for an `all_stores` card: `anchor` is the checkpoint handed over (§19.4), and `since` and
  `coverage_start` are the latest of the answering store's own and the entries', each checked for
  its store as §6 and §11.5 check it. It does not require them to equal the answering store's. It
  is `NOT_CHECKED` without every store's first checkpoint and coverage start.
- `counts_recompute` needs, for `all_stores`, every store handed over as §11.7 says (with what §18
  needs for a settlement), each listed store's checkpoint verified under its `checkpoint_key` and
  `shelf_log_id` and its `since` and `coverage_start` recomputed; without that for every store it
  is `NOT_CHECKED`.
- **That the list is every store is the holder's statement.** No verifier can show that a holder
  has no other store, so no property says it, and a page does not say it as checked.
- A verifier or page shows the card's time, and with any count what it covers. Where the holder is
  a buyer, for `this_store`:

  > Counts the deals in the one store this buyer showed you. The buyer may keep others.

  for `all_stores` with an empty `stores`:

  > Counts this buyer's deals in 1 store. The buyer says it has no other. Nobody can check that.

  and for `all_stores` with one entry or more, where `{n}` is `1 + len(stores)`, so 2 or more and
  always "stores":

  > Counts this buyer's deals in {n} stores that the buyer listed. Nobody can check that the list
  > is complete.

  For a seller's card a page shows the value of `covers` as it is until words for it exist.
- For an `all_stores` card, a verifier or page does not say that a dispute's answer or a ruling's
  state is as of the card's one time, as §16 and §17 have it for one store. It says that the counts
  join readings of the holder's stores taken up to an hour before the card's time, and that a state
  may have changed since. The card carries totals only, so no part is shown per store.

### 19.6 Security and privacy considerations

- An `all_stores` card discloses every listed store's key and checkpoint. A party that later sees
  one of those keys, or is shown it by another counterparty, connects the two. This is the
  holder's choice for that card and cannot be taken back.
- Two stores' cards carry one `policy` digest when both stores have one policy. That connects
  nobody while every holder has the same default policy, and does when the holder has changed it: a
  holder keeps its per-counterparty stores on the default policy, and a claim that two such stores
  share nothing does not cover a holder that has not.
- A `this_store` card carries no key or checkpoint of the other stores. It can show a better record than the
  holder has: it says what it covers, and a reader does not take it as the holder's whole record.
- A holder can leave a store out of an `all_stores` card. The card does not protect a reader
  against that.

## 20. `standard_history_slice/1` (proposed): one value range

**Status of this section.** Proposed text (actionstate#4212, part A). Nothing reads or writes
`standard_history_slice/1`, it has no vectors, and no code is to be written for it before the
product owner approves this text.

A card under `/1` to `/10` shows a holder's whole window. A **sliced card** answers one question:
how did this holder's sales go in one value range? It is the first card a shop shows a buyer, and it
does not show the shop's whole record. It is its own derivation, not a later revision of
`standard_history`: it takes the place of no token, and `/1` to `/10` are unchanged by it, in every
member, value, rule, document and vector. Where this section does not restate a rule, the rule it
names applies. It is not an instance of the History frame: its requester need not name the anchor
(HF §4.2), since it cannot know which one a week's card is at. It takes HF §4.3 (envelope
acceptance) and HF §4.4 as they stand.

### 20.1 The request

A **slice** is one currency and one decade on §5.3's grid. The requester names it, from what it is
about to buy; the holder does not. The derivation token carries it:

`standard_history_slice_<currency>_<decade>/1`

- `<currency>` is an ISO 4217 alphabetic code, or `BTC`, written in lowercase (`usd`, `btc`). For a
  CAIP-19 asset type it is `asset_` and the SHA-256, 64 lowercase hex, of the UTF-8 of the type as
  §4 writes it, since a token holds lowercase ASCII alone [ER "Derivation"].
- `<decade>` is `d` and the decade in decimal with no leading zero (`d0`, `d2`), `dm` and its size
  for a negative one (`dm6`), or `zero` for the zero-amount band (`null` on the card).

So `standard_history_slice_usd_d2/1` is $100 to under $1,000. No other spelling is a token of this
family. The request is the IP request [IP §6.1] with `subject` `{"full_history": null}`, `profile`
`"evidence-interop/3"`, that `derivation`, and `coverage` `{"min_freshness": <time>}`, or
`{"expected_pin": <anchor>}` where the requester already holds the week's anchor.

A holder that serves this derivation answers **every** token of this family whose currency is an
ISO 4217 alphabetic code, `BTC` or an asset type its host profile names (SH-2) and whose decade is
`zero` or from -12 to 12, whether or not it has ever dealt there: which ranges it answers never
depends on its records. Any other token is `derivation_unsupported`.

### 20.2 One card a week

- **The week** is the ISO 8601 week of a time in UTC: Monday `00:00:00Z` up to the next.
- A week has **one anchor for every slice**: the first shelf checkpoint [SF §1] of that week at or
  after the coverage start, that is, of those, the one of the smallest shelf log size, so that two
  checkpoints of one second are told apart. The holder does not choose it. A week with no such
  checkpoint has no card. A verifier that holds an earlier checkpoint of that log (a smaller size,
  the same week, at or after the coverage start) reports `as_of` `FAIL`. Nothing handed over today
  shows that there is none earlier, so no verifier says the anchor was shown to be the week's first.
- For one holder key, one slice and one week there is **one card**: every requester gets the same
  artifact bytes. A holder answers with the card of the latest anchor that meets the request, and
  refuses `coverage_unsatisfiable` when its anchor does not meet `min_freshness` or is not the
  `expected_pin`. It cuts no checkpoint in order to answer.
- **What a verifier remembers.** Only a standard card (§20.4) in an accepted envelope (HF §4.3) is
  remembered, so nothing that the holder key did not sign can displace a card. The verifier keeps
  the artifact, under the holder key (the envelope's `responder`), slice and week of `anchor_time`.
- A later card conflicts with a remembered one when both are of one holder key and week and either
  their slice is the same and their artifact bytes differ, or their `anchor`, `anchor_time`,
  `holder_kind`, `controller_class`, `since`, `coverage_start` or `unpaid_losses_all_ranges`
  differ. It conflicts too when it gives one `anchor` another `anchor_time`. The verifier reports
  `one_per_week` `FAIL` for the later card, shows none of its counts, and keeps the result: the
  same card is not passed later.

### 20.3 Counting

- **The window** is the 12 months ending at the anchor's time `T`, computed as §5.1 computes
  `{"months": 12}`. No policy sets it, and the card names no policy.
- **The sales of the slice** are the deals in the window on which the holder's `role` is `provided`
  (§5.2) and whose agreed amount is in the slice's currency and decade (§5.3): the deals the holder
  sold. A deal the holder bought is in no floor, no dispute and no loss of a slice, so a holder
  cannot raise its floor by buying. A basket is one deal with one amount. A deal with no recorded
  amount is in no slice. What counts as one deal, a renewal of a subscription included, is the host
  profile's mapping (SH-2). Every such sale counts, whatever its `counterparty_class`. Deal entries,
  rows, outcomes and the time each record is read at are §11.1 to §11.4's, as §14 and §15 hold them.
- **Test and simulated orders** are not deals of this derivation: a host MUST NOT form a deal entry
  for one, so it is in no member of the card. Which orders those are is the host profile's (SH-2).
- **The floor.** The card does not say how many sales the slice holds. It says the highest of these
  the number reaches: `"under_10"` (0 to 9), `"10_or_more"`, `"50_or_more"`, `"250_or_more"`,
  `"1000_or_more"`. A slice with no sale is `"under_10"`: it is a card, never a failure and never
  `no_such_subject`.
- **Disputes** are the disputes with `side` `received` of the slice's sales, counted exactly, by
  outcome and finality as §16.2's `by_outcome`: `open`, `withdrawn`, and `for`, `against`, `split`
  and `no_finding`, each provisional and final apart. Finality is §16.1's, as of `T`.
- **Disputes lost** are those counted in `against_final`, and no others. Each is read, from the
  disputed row's result (§11.2), as **made good** (remedy `made`), **not made good** (remedy `due`
  or `not_honoured`) or **no remedy ordered** (remedy `none`). So a deal entry's dispute carries one
  member more than `/7`'s, `remedy`, REQUIRED when its `outcome` is `against` and its `finality` is
  `final`.
- **Losses not made good, in every range.** One number for the whole holder, of the deals in the
  window, of any amount or none, sold and bought alike: a shop that did not pay a supplier is
  conduct too, and this number shows no volume. A deal is in it, once, when its outcome is `did_not_hold`
  (§11.3), it is not `remedied` (§11.4), and a row the holder owed either is `ruled` with remedy
  `not_honoured` by a final ruling, or is unmet with a remedy other than `made` and does not rest
  on a provisional ruling (§16.1): a ruling a challenge can still change is not shown as a loss. It is a number of deals alone: no total beside it, no range, no amount.
  So that two hosts read one row alike, a row result of this derivation's deal entry carries one
  member more, `provisional`, REQUIRED and a boolean: `true` exactly when the row's status is
  `ruled` and that ruling is provisional as of `T`. A host that cannot say which ruling a row
  rests on refuses with `no_such_subject` (§11.2).

### 20.4 The card

A `standard_history_slice/1` card is a JSON object with exactly these members, all REQUIRED:

| Member | Value |
|---|---|
| `derivation` | `"standard_history_slice/1"` |
| `slice` | `{"currency", "decade"}`, as §20.1: `decade` an integer or `null` |
| `holder_kind`, `controller_class`, `anchor`, `since` | as §4 |
| `anchor_time` | the time of the checkpoint `anchor` names, an IP §5.2 time |
| `coverage_start` | as §11.6 (§11.5) |
| `window` | `{"months": 12}` and no other value |
| `counts_label` | `"self_reported"` (§18.1) |
| `sales` | one of §20.3's five floor values |
| `disputes` | a tally: `of`, `open`, `withdrawn`, `for_provisional`, `for_final`, `against_provisional`, `against_final`, `split_provisional`, `split_final`, `no_finding_provisional`, `no_finding_final` |
| `lost` | a tally: `of`, `made_good`, `not_made_good`, `no_remedy_ordered` |
| `unpaid_losses_all_ranges` | an integer, 0 or more |

No other member is allowed, at any level: in particular no number of deals, no outcome count, no
role count, no other range and no amount. Any change to a member, a value list or a counting rule
is a new token. `unpaid_losses_all_ranges` is the one count without an `of`: its total would be the
holder's volume.

**Denominators.** `disputes`' other members partition its `of`; `lost.of` equals
`disputes.against_final`, and its three parts partition it.

**Card properties** (§6):

| Property | Check | Needs |
|---|---|---|
| `card_form` | exactly the members above with the values they fix; `window` is `{"months": 12}`; `since` and `coverage_start` as §11.7, and `coverage_start` not after the month of `anchor_time` | the card |
| `counts_integral` | §6, a `decade` alone may be negative | the card |
| `denominator` | "Denominators" above | the card |
| `envelope_binding` | the envelope's `derivation` is §20.1's token for the card's `slice`; its `anchor.digest` is the card's `anchor`; its `anchor.freshness`, where it is a time, is `anchor_time`; `anchor_time` is not after `issued_at` | the card and the envelope |
| `one_per_week` | §20.2 | the cards already remembered |
| `as_of` | `anchor`, `anchor_time`, `since` and `coverage_start` against the checkpoints they name | those checkpoints |
| `counts_recompute` | every count and the floor equal §20.3's over the whole-shelf handover (§11.7) | the handover |

A **standard card** has `card_form`, `counts_integral` and `denominator` `PASS` and no property
`FAIL`. `as_of` and `counts_recompute` may be `NOT_CHECKED`. `envelope_binding` is `NOT_CHECKED` only
for a card held without its envelope, and `one_per_week` only when no card of the same holder key
is remembered for that week or for that anchor; otherwise each is `PASS` or `FAIL`. A
card held without its envelope is shown from the card alone, never as the answer to a request. The
handover shows every deal, so a buyer is not normally given it, and `counts_recompute` is then
`NOT_CHECKED`: the counts are the holder's statement. A verifier that does not know this derivation
reports it unknown, checks no property and shows none of its counts: never `PASS`.

### 20.5 What a verifier shows

From the card alone: the range; that the counts are the holder's own ("by its own count"); the
floor, in words ("fewer than 10", "10 or more", and so on), as sales and never as a number of them;
the 12 months by the date they end (`anchor_time`), never as "the last 12 months"; `since`; the
coverage start, where it is inside those months, with what §11.8 says of it; the disputes received
on those sales by how they ended, a provisional ruling never as decided; the final losses, and how
each was made good or not; and the losses not made good in any range. For example, the sentence a
reader prints:

> By its own count: 250 or more sales of $100 to under $1,000 in the 12 months to 22 December 2026.
> 3 disputes on those sales: it lost 1 and made it good, 2 were decided for the shop. No loss left
> unpaid on sales or purchases in any range.

No verifier says, from a card alone, that an outside record confirms its counts or that none is
left out. With a completeness statement it accepts (§21) it says of the sales a witness holds what
§21.3 gives and nothing more: never that a witness confirms the counts, the disputes or the losses.

### 20.6 Who is answered

A holder whose card for an unknown requester is the sliced one MUST NOT, unless its policy says
otherwise for that requester, answer a `/1` to `/10` request from an unknown requester: it refuses
`policy_declined` (§3 "Who is answered"). Nor does it hand such a requester the deal material of §6
"Handing the material" or the handover of §11.7. Any of them would give the exact counts the floor
withholds.
A disclosure of more to a named requester is SH-6, never a sliced card.

### 20.7 Security and privacy considerations

- **Every slice can be asked for.** A requester that asks for each range learns a floor for each
  and, adding them, the disputes the holder received on the priced sales of the ranges it answers. Where a range holds few
  deals, or cards of several weeks are compared, a reader may work out more than any one card says
  (§9 "Differencing").
- **The floor is cheap to reach** with invented buyers. The dispute counts are what a reader can
  weigh.
- **The holder sets the range when it signs**: it can split one order into two below a range's
  edge.
- **The week's first checkpoint is not shown** (§20.2): no handover carries the log's earlier
  checkpoints, so a holder can anchor at a later one and only a verifier that holds an earlier one
  sees it. Showing it is actionstate#4221.
- **A second store or key** (§19) is not covered: the card counts the deals of one shelf log.
- **A dispute can be kept off.** A card shows the disputes the holder's records hold
  (actionstate#3792). `unpaid_losses_all_ranges` has the same limit.
- **Differencing** (§9, §11.9): a holder key that serves Standard Histories under
  `inference-service-history/0`, `/1` or `/2` MUST NOT serve this derivation either.

**Documents and vectors.** A counting table, a wording pack, their digests and the vectors
(`testdata/standard-history-v0/`) come with the code. The token family of §20.1 is defined by this
document, like `/1` to `/8`, and `REGISTRY.md` §16 does not list it.
The vectors cover: each floor value; a slice with no deal; a deal of 1,000.00 units in the decade
of 1,000 and one of 999.99 in the decade below it; 9 and 10 sales; a purchase beside 9 sales with a dispute
received and finally lost, not made good, which leaves the floor `under_10`, is in neither
`disputes` nor `lost`, and is in `unpaid_losses_all_ranges`; the zero band and a negative
decade; each way a dispute ends, provisional and final; one deal with a provisional and a final
ruling; an unpaid loss in another range and on an unpriced deal; an unmet row beside a disputed one
that is not yet a loss; a test order left out; a week across a year's end; the same card twice, a second
card for one slice and week, then the second again (still `FAIL`), and two slices with different
anchors, one anchor given a time in another week, two checkpoints of one second, of which the smaller size is the
anchor, and a card at a later checkpoint beside the earlier one held. As
negatives: an exact number of deals on the card, a second range, another window, a token that does
not match the slice, and an unknown requester asking for `/9` or for the handover.

## 21. The completeness statement (proposed): an outside record beside a sliced card

**Status of this section.** Proposed text (actionstate#4212, part B). Nothing reads or writes a
completeness statement, it has no vectors, and no code is to be written for it before the product
owner approves this text. actionstate#4257 is built first: the statement needs a recount of the
card that passes (§21.2), and until a verifier can tell a test order in the handover from a real
one, a shop that left out even one test order gets no statement.

A sliced card (§20) is the holder's own count: the holder can keep a sale off it. This section adds
one thing, a **completeness statement** by one outside witness, so that a reader may be told that,
of the sales **reported to that witness**, none is left out, for the sales and with the one
exception §21.3 names: a sale agreed in the last five minutes before the card's anchor.

The statement travels beside a `standard_history_slice/1` card and changes no member, value or
counting rule of it, so it takes **no new derivation token**. A reader that does not know the
statement shows the card as before, as the holder's own count. A card under a new token would be
unknown to that reader, which would show none of its counts (§20.4).

**Signatures** in this section are Ed25519. Each is over a label, `0x0A`, and the JCS form of the
object without its `signature` member; `signature` is 128 lowercase hex and a key is the 64
lowercase hex of the public key.

### 21.1 How the witness learns of a sale

The agreement of a sale names the witness and its key. With its own signature on the agreement,
which it gives **last**, the holder gives the buyer a **registration**, which holds these members
and nothing else:

| Member | Value |
|---|---|
| `registration` | `"standard_history_slice_sale/1"` |
| `holder_key` | the key the holder's card envelopes are signed with |
| `buyer_key` | the key the buyer uses with this holder |
| `agreement` | the SHA-256 of the JCS form of the signed agreement |
| `agreed_at` | the time of the agreement as the holder gives it when it signs; a deal entry made for the sale has the identical `agreed_at` (§11.2), to the second (§1) |
| `slice` | the range of the agreed amount (§20.1), or `null` for a sale with no amount |
| `test` | `true` for a test or simulated order, else `false` |
| `signature` | by `holder_key`, label `standard_history_slice_sale/1` |

The buyer's software checks the signature and every member against the agreement it holds. A
registration passes only when, by the buyer's clock, its `agreed_at` is no earlier than 300
seconds before the buyer signed the agreement and no later than 300 seconds after the buyer
received the holder's signature on it (the allowance of §11.2 "Agreed no later than witnessed"),
whenever the registration itself arrives, so that one left out and sent later still passes; and
its `test` says what the sale
is under §20.3: `true` when the offer the buyer accepted says the payment is a test, as the host
profile names that mark (SH-2), or the payment network is one the host profile does not name as
real money, and `false` otherwise.

**When payment waits for it.** Only where this holder showed, in this deal, a card with a
statement the software accepted (§21.2), as judged when it was shown and kept with the deal, does
the buyer's software not pay until a registration that passes arrives, and it tells the person
why. It does not say the sale was never agreed: both have signed. There, the buyer's software signs
the agreement only when it names the witness that signed that statement, and its key; otherwise it
tells the person why it did not sign. Every other holder sells as today, and the software says
nothing of it.

The buyer sends the registration to the witness, and nothing else of the deal; the holder may send
it too. A sale is never held for the witness: when the witness cannot be reached the sale goes on,
and the registration is sent again later. One that arrives after a card's `anchor_time` adds to the
floor of a later card's statement only (§21.2). The witness checks the
signature, records the registration and the time it received it, and answers with a receipt:
`{"receipt": "standard_history_slice_receipt/1", "registration": <the signed registration>,
"received_at", "witness_key", "signature"}`, signed with the label
`standard_history_slice_receipt/1`.

A buyer uses **one key for each holder** it deals with, so that a buyer key does not join its
purchases from two holders.

### 21.2 The statement

The holder asks the witness for a statement about one card. The witness asks the holder for that
card as any requester does (§20.1), so that it holds its own request, and the holder hands it the
whole-shelf handover the card was counted from (§11.7). The witness signs only when all of these
hold:

- it accepts the card's envelope as the answer to its request (HF §4.3), and holds at least one
  registration under the envelope's `responder` whose agreement the handover holds and names this
  witness and its key;
- the card is a standard card (§20.4), its `as_of` and `counts_recompute` are both `PASS`, and the
  witness holds no other card of that holder key that it conflicts with (§20.2);
- for every registration it holds under that key when it signs, whenever it received it, with
  `test` `false` and an `agreed_at` in the card's window: the handover holds a deal entry whose
  agreement has that digest, whose `role` is `provided`, and whose `agreed_at` and amount range are
  the registration's. One whose `agreed_at` is within the 300 seconds before the card's
  `anchor_time` may be missing, since the sale may not have been in the log yet.

Where the handover holds such an entry and its agreement does not name this witness and its key,
the registration does not stop the statement and is not counted in `sales`: it is not a sale
reported to this witness, and the handover holds it, so the card counts it where it is in the
card's range. Without this a buyer could stop a shop's statement by sending a registration to a witness
the agreement does not name.

The witness counts each agreement once for a holder key: the same registration sent again, by
either party, is the one it already holds, with the time it first received it. It keeps, too, a
registration of the same agreement that differs from one it holds in any member, `signature` aside,
and signs a receipt for it: the holder has then signed two accounts of one sale. While it holds two,
in either order of arrival, it signs no statement for that holder key, unless the signed agreement,
handed to it with the handover, shows which account is true. It then keeps both as evidence, and
for the matching below and for `sales` it reads only the one the agreement bears out, with the time
it first received that one.

A registration received after `anchor_time` adds nothing to this card's `sales`, and is checked
all the same. A sale agreed well before the anchor is in the log the anchor commits, however late
it was reported: where the handover does not hold it, the witness signs nothing. `agreed_at` alone
places a sale in or out of the window, and the holder may give any time a buyer accepts (§21.1), so
it can move a sale agreed near either end of the window out of it.

The statement has exactly these members:

| Member | Value |
|---|---|
| `statement` | `"standard_history_slice_complete/1"` |
| `holder_key` | the envelope's `responder` |
| `witness_key` | the witness's own key |
| `card` | the SHA-256 of the card's octets |
| `sales` | how many of this holder's sales the witness holds for the card: the registrations with `test` `false`, the card's `slice`, an `agreed_at` in its window and more than 300 seconds before its `anchor_time`, received by its `anchor_time` and held by the handover as above, its agreement naming this witness and its key, as one of §20.3's five floor values |
| `complete` | `true`: there is no statement that says otherwise |
| `issued_at` | the time it was signed |
| `signature` | by `witness_key`, label `standard_history_slice_complete/1` |

The card it names carries the slice, the disputes and the losses. Of numbers, the statement adds
only the floor of the sales the witness holds, never their exact number. It travels beside the card's envelope. A reader accepts
it **without a call** to the witness or to anyone, when the signature verifies under a witness key
the reader trusts that is not the holder's; the card is a standard card (§20.4) with no property
`FAIL`, `one_per_week` among them; `holder_key` is the accepted envelope's `responder`;
`card` is the SHA-256 of the octets shown; `sales` is not above the card's `sales`; and the card's `anchor_time` is at or before
`issued_at`, which is at or before the reader's time and no more than **24 hours** before it
(five minutes of clock difference are allowed at either end).

### 21.3 What a verifier shows

With a statement it accepts, a reader adds to §20.5's words:

> An outside record, kept by {witness}, holds {floor} of this shop's sales of {range} for the 12
> months to {date}, and none of them is left out. It counts only sales reported to it by then. It
> does not cover sales agreed in the last five minutes before that.

where `{witness}` is the reader's own name for that key, `{floor}` is the statement's `sales` and
`{range}` the card's `slice`, both in §20.5's words ("50 or more", "$100 to under $1,000"), and
`{date}` is the card's `anchor_time`, as §20.5 writes it. The last two sentences are never left
off: without them, a floor of "fewer than 10" could be untrue of what the witness holds. A sale
agreed near either end of the months may have been dated outside them (§21.2).
Without an accepted statement it says nothing of the kind, and shows the card as the holder's own
count. A statement never changes a count, and no reader says of it that the disputes are complete.

### 21.4 What it does not show

- **Only sales this witness was told of.** A sale whose registration nobody sent, or whose
  agreement names no witness or another one, is not counted in this statement. A shop chooses with
  each buyer which witness an agreement names, so one witness's statement says nothing of the sales
  that name another. Where the shop showed no statement the buyer's software accepted, a buyer that
  wants its sale counted can name a witness it trusts in the agreement, and sends the registration
  to that witness.
- **Disputes.** The statement covers sales: a sale on the card can still have its dispute left
  off (§20.7, actionstate#3792). Closing that is a later piece, a way to see the disputes a holder
  left out, which actionstate#3792's ruling put off; nothing here does it.
- **A second store or key** (§19). The witness holds registrations by holder key: a shop that
  sells under another key has another record, and nothing here joins them.
- **That the buyers are real.** A shop can invent buyers and report those sales too, and the
  witness holds them as it holds any other. The dispute lines are what a reader can weigh.
- **A sale called a test.** The holder states `test`; a buyer's software that accepts `true` for a
  real order leaves it uncounted.
- **The witness sees far more than the sales reported to it.** Its recount needs the whole-shelf
  handover, which shows it every deal in the holder's log, in every range, bought and sold. It also
  holds the exact number of each holder's reported sales in each range, which the card hides from
  everyone else, and when each was agreed. Whatever in the records joins one buyer's deals across
  the holders it serves is open to it, and separate buyer keys do not prevent that. This is more
  than the project says of its witness today, which sees "never content" for the time stamps of a
  shop's checkpoints (`skills/deal/references/setup.md`). If the project's witness offers statements, a
  shop turns it on itself, it is described apart from the time stamp, and that page changes with
  the code.
- **The witness is trusted** for what it received and when. Which witness a reader trusts by
  default is for the product owner to decide: if it is the one the project runs, the project is the
  party that vouches.
