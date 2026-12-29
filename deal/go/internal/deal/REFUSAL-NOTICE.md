# The adjudicator's refusal notice

What `deal receive` reads when an adjudicator refuses a dispute (actionstate#3640; the reader is
`deal_v1_notices.go`). It is not an x-deal-v1 record: it is kept beside the deal and sealed in no
book.

One JSON object with these members, all strings but `keys`, and no others (each
once, under its own name, in any order):

| member | value |
|---|---|
| `ruling` | `refused` |
| `adjudicator` | the Ed25519 public key that signs, 64 hex; it must be the key id the deal's agreement names |
| `case_log` | the case book's log id (`xdealv1.CaseLogID`, PROFILE.md "The case book") |
| `dispute` | the record digest of the refused dispute, as `deal dispute` prints it |
| `row` | the disputed row's id |
| `keys` | `{"buyer": …, "seller": …}`, each party's record key id |
| `reason` | `not_a_case` (the dispute and records are not a case the adjudicator can rule on) or `rules_unavailable` (the rules the agreement names are no longer published) |
| `refused_at` | RFC 3339 UTC to the second, `Z` |
| `note` | the fixed sentence of the reason: for `not_a_case`, `refused; no ruling will be made on this dispute; a new dispute may be filed`; for `rules_unavailable`, `refused; no ruling will be made on this dispute; the rules the agreement names are not published` |
| `signature` | Ed25519 signature, 128 hex |

**Signed bytes.** The line `x-deal-v1/adjudicator-refusal/v1` and a newline, then the JCS form
(RFC 8785) of the object without `signature`. The file itself may be written with any spacing,
escaping and member order.

**Test vector.** The key is the Ed25519 seed of 32 bytes `07`; `row` holds characters that JSON
writers escape differently.

```json
{"ruling":"refused","adjudicator":"ea4a6c63e29c520abef5507b132ec5f9954776aebebe7b92421eea691446d22c","case_log":"case/00000000000000000000000000000000","dispute":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","row":"livraison <&> é","keys":{"buyer":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","seller":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"},"reason":"rules_unavailable","refused_at":"2026-12-26T12:00:00Z","note":"refused; no ruling will be made on this dispute; the rules the agreement names are not published","signature":"b42d13ba47011919dd065ddb82b941cc586736d352e59c661af9d77875a67ccd399886836cca4329bfeed901535dfc5de9d78555f66b09e7dc1ec828a0b7fb0a"}
```

## In a copy made for someone else

A copy that shows a dispute (counterparty, auditor, adjudicator) carries the refusals that stand, each as
received, in the bundle extension `x-deal-notices/v0` as `{"refusals": [...]}` (actionstate#3643). It
never carries the other side's challenges, which are that side's records. A reader that does not know the
extension ignores it and shows the dispute as its records leave it.

A copy from which the refusal has been removed reads as open, and its absence cannot be detected from the
copy: the notice is sealed in no record, and nothing the report signs names it.
