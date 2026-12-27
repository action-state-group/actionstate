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
| `note` | exactly `refused; no ruling will be made on this dispute; a new dispute may be filed` |
| `signature` | Ed25519 signature, 128 hex |

**Signed bytes.** The line `x-deal-v1/adjudicator-refusal/v1` and a newline, then the object without
`signature` as compact JSON, members in the order of the table (`buyer` before `seller`), strings
escaped as Go's `encoding/json` writes them.

**Test vector.** The key is the Ed25519 seed of 32 bytes `07`:

```json
{"ruling":"refused","adjudicator":"ea4a6c63e29c520abef5507b132ec5f9954776aebebe7b92421eea691446d22c","case_log":"case/00000000000000000000000000000000","dispute":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa","row":"delivery","keys":{"buyer":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb","seller":"cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"},"reason":"not_a_case","refused_at":"2026-12-26T12:00:00Z","note":"refused; no ruling will be made on this dispute; a new dispute may be filed","signature":"61a74bfd78a3d960a90a209862d54e14ba09ed6388f771ce2ac7fcae8f936d46f90fc4dada66b250f83c9c7de6e2a0845c76b7982d3287530363d681cf76ea01"}
```
