# Fixed bytes of package deal (actionstate#3962)

`*.input.json` are hand-written inputs. Every other file is what
`../../fixedbytes_test.go` writes from them, using the fixed keys, clock and
random streams of `newSide` (`deal_test.go`).

Source of the expected bytes: **actionstate/v0.47.0** for every file, except
that `order-commitment.txt` is v0.47.0's `dealprofile.CommitText` (v0.47.0 has
no `deal.OrderCommitment`). Main at b9b94ac6 writes the same bytes.

To check against the release, copy the test and this whole directory into a
worktree of the tag, drop `TestFixedOrderCommitment` and the `strings` import there, and
run with `FIXEDBYTES_OUT=<empty dir>`: the files of that directory are the
release's bytes.

A change to these files is a change to signed or digested bytes.
