# Fixed bytes of package deal (actionstate#3962)

`*.input.json` are hand-written inputs. Every other file is what
`../../fixedbytes_test.go` writes from them (and, for the offer with no layer,
from `offerTo` of `deal_test.go`), using the fixed keys, clock and random
streams of `newSide` (`deal_test.go`). No file holds a Lightning preimage.

Source of the expected bytes: **actionstate/v0.47.0** for every file except
these, which are the branch's (test/3962-fixed-bytes, from 66ae8f7e1):

| File | Difference from v0.47.0 |
|---|---|
| `order-commitment.txt` | v0.47.0 has no `deal.OrderCommitment`; the file is its `dealprofile.CommitText`, the same bytes |
| `order-statement.pair.json` | v0.47.0 has no `Store.OrderStatement` and no `order` member of a statement |
| `receipt.cash.pair.json`, `receipt.cash.member.json` | v0.47.0 has no `cash` payment_ref type (`xdealv1.CashType`) |

To check against the release, copy the test and this whole directory into a
worktree of the tag. There, drop `TestFixedBytesOfACashReceipt`,
`TestFixedBytesOfAnOrderStatement` and `TestFixedOrderCommitment` (none builds
at the tag) and any import left unused, and run `go test -run TestFixed` with
`FIXEDBYTES_OUT=<empty dir>`: the files of that directory are the release's
bytes.

A change to these files is a change to signed or digested bytes.
