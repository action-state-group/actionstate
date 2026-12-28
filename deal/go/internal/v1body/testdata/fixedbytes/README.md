# Fixed bytes of package v1body (actionstate#3962)

`propose.input.json` is hand-written. `propose.body.json`,
`propose.payload.json` and `propose.digest.txt` come from the record types of
**actionstate/v0.47.0** (`dealprofile/xdealv1`), generated in a worktree of the
tag with this test and a copy of `v1body.go`: the package `internal/v1body`
itself is newer than v0.47.0, so `As` is **main**'s (b9b94ac6). Main writes the
same bytes.
