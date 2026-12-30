# Group 7 Pinned-Bytes Fixtures (actionstate#4054)

These expected JSON files pin the outputs, stored records, and refusal texts of:

1. `deal_terms_seal.go` (`terms_seal.json`)
2. `deal_verifier_statement.go` (`verifier_statement.json`)
3. `deal_v0_witnessed.go` (`v0_witnessed.json`)
4. `deal_registered_only.go` (`registered_only.json`)
5. `deal_profile.go` non-`#4175` gaps (`profile_gaps.json`)

Every case targets paths that survived deliberate breaks against the existing
test suite (avoiding duplication with existing tests and with `#4175`'s
`testdata/fixed-bytes/profile-members.json`).

## Source of expected bytes

All five expected JSON files are generated strictly from the released
`deal/go/v0.51.0` tag (`a51112d7699be52786cfd5ba34307b49560dd3b0`), never from
`main` and never in a normal test run.

To regenerate into a separate staging directory from the released tag:

```sh
mkdir -p /tmp/g7-v0510 /tmp/g7-out
git archive deal/go/v0.51.0 | tar -x -C /tmp/g7-v0510
cp deal/go/internal/deal/pinned_group7_helpers_test.go \
   deal/go/internal/deal/pinned_terms_seal_test.go \
   deal/go/internal/deal/pinned_verifier_statement_test.go \
   deal/go/internal/deal/pinned_v0_witnessed_test.go \
   deal/go/internal/deal/pinned_registered_only_test.go \
   deal/go/internal/deal/pinned_profile_gaps_test.go \
   /tmp/g7-v0510/deal/go/internal/deal/
(cd /tmp/g7-v0510/deal/go && PINNED_GROUP7_OUT=/tmp/g7-out go test -count=1 -run '^TestPinned(TermsSeal|VerifierStatement|V0Witnessed|RegisteredOnly|ProfileGaps)$' ./internal/deal)
```

Normal `go test` runs read `testdata/pinned/group7/*.json` read-only and never
write to them.
