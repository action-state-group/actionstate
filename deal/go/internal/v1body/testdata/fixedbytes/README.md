# Fixed bytes of package v1body (actionstate#3962)

`propose.input.json` is hand-written. `propose.body.json`,
`propose.payload.json` and `propose.digest.txt` come from the record types of
**actionstate/v0.47.0** (`dealprofile/xdealv1`), generated in a worktree of the
tag with this test and a copy of `v1body.go`: the package `internal/v1body`
itself is newer than v0.47.0, so `As` is **main**'s (b9b94ac6). Main writes the
same bytes.

`bodies.zero.txt` is the body `As` returns for the zero value of every body
type, as `encoding/json` writes it. Every line is what the same test writes at
**actionstate/v0.47.0**, except `xdealv1.ChallengeDecisionBody`, a type
v0.47.0 does not have: that line is the branch's, and its call is dropped to
build the test at the tag.
