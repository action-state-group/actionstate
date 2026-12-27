- `capsulectl-deal`, `capsulectl-book` and `capsulectl-actionstate` build with `engine/go` v0.48.0. The default buyer pack
  is `asg/everyday/0.3.12`, which adds rule 28, what the agent recorded before a purchase (actionstate#3628). It records
  only: it never asks and never stops a purchase, and reads `not_applicable` until the tool sends the notes.
- A Result with a reconcile claim whose `sufficiency` is not the one its own tallies give (`SATISFIED` beside an
  `insufficient` tally above 0) is refused wherever one is read: `book result open` and `book report build` now refuse it
  too, also when an earlier version sealed it, and `book result build` words its refusal as every other cross-check,
  `the Result does not cross-check` (agent-action-capsule go/v0.37.0).
- `book respond` and `deal node respond` answer an Evidence Request whose `profile` is the empty string with the
  versions they support; only a request without the member is told that it names no profile.
