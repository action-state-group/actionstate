# Group 7 Pinned-Bytes Fixtures (actionstate#4054)

These expected JSON files pin the outputs, stored records, raw bytes, and
refusal details of:

1. `deal_terms_seal.go` (`terms_seal.json`)
2. `deal_verifier_statement.go` (`verifier_statement.json`)
3. `deal_v0_witnessed.go` (`v0_witnessed.json`)
4. `deal_registered_only.go` (`registered_only.json`)
5. `deal_profile.go` non-`#4175` gaps (`profile_gaps.json`)

The suite focuses on paths that survived deliberate breaks against the existing
test suite and PR `#4175`'s `testdata/fixed-bytes/profile-members.json`, while
including the baseline success cases needed to set up or contrast those paths
(and pinning exact raw bytes and complete refusal states).

## Source of expected bytes

All five expected JSON files are generated strictly from the released
`deal/go/v0.51.0` tag (`a51112d7699be52786cfd5ba34307b49560dd3b0`), never from
`main` and never in a normal test run.

Normal `go test` runs read `testdata/pinned/group7/*.json` read-only and fail
with an error (never skip) if `PINNED_GROUP7_OUT` (or any other group's
generation variable) is set in the environment. Regeneration requires building
with `-tags=pinned_group7_gen`, and staging refuses directory symlinks,
ancestor symlinks resolving into `testdata/pinned/group7`, destination file
symlinks, and hardlinks.

To regenerate into a separate staging directory from the released tag:

```sh
mkdir -p /tmp/g7-v0510 /tmp/g7-out
git archive deal/go/v0.51.0 | tar -x -C /tmp/g7-v0510
cp deal/go/internal/deal/pinned_shared_helpers_test.go \
   deal/go/internal/deal/pinned_group7_gen_disabled_test.go \
   deal/go/internal/deal/pinned_group7_gen_enabled_test.go \
   deal/go/internal/deal/pinned_group7_helpers_test.go \
   deal/go/internal/deal/pinned_terms_seal_test.go \
   deal/go/internal/deal/pinned_verifier_statement_test.go \
   deal/go/internal/deal/pinned_v0_witnessed_test.go \
   deal/go/internal/deal/pinned_registered_only_test.go \
   deal/go/internal/deal/pinned_profile_gaps_test.go \
   /tmp/g7-v0510/deal/go/internal/deal/
(cd /tmp/g7-v0510/deal/go && PINNED_GROUP7_OUT=/tmp/g7-out go test -tags=pinned_group7_gen -count=1 \
  -run '^TestPinned(TermsSeal|VerifierStatement|V0Witnessed|RegisteredOnly|ProfileGaps)$' ./internal/deal)
```

## Wall-clock sites (cannot be injected via existing parameters)

`deal_v0_witnessed.go`, `deal_registered_only.go`, and `deal_profile.go` make
no wall-clock reads and all their pinned outputs are 100% deterministic.

The remaining three wall-clock sites read `cli.Clock()` without a time
parameter; each stored timestamp is checked against the exact zero-padding call
window (`[before.Truncate(Second), after.Truncate(Second)]`) via
`pgSharedCheckWallClock`, tied to the stored record/file and case inputs, and
verified cryptographically before normalizing:

- `deal_terms_seal.go:214` (`sealTermsResult`): reads `cli.Clock().UTC().Truncate(time.Second)` for the sealed Result Capsule timestamp (while book `CommittedAt` and checkpoint time come from the fixed shelf clock and `generated_at` comes from the case input).
- `deal_share.go:2042` (`recordShare`, called by `shareTermsResult`): reads `cli.Clock()` for the disclosure record sealed onto the deal's disclosures log.
- `deal_verifier_statement.go:251` (`dealVerifierStatementCommand` CLI): passes `cli.Clock()` to `issueVerifierStatement` (`issueVerifierStatement` itself is pinned directly at a fixed `time.Time`).
