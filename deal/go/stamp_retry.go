package deal

import (
	"context"
	"time"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// A stamp keeps a deal book it could not read status of (the book changed while it was read, or a shelf call failed) without
// a fact (capsule-evidence TickResult.Unstated); a deal new at that stamp is then no entry of the card cut from it, and the
// card says all met (evidencebook#2597). A stamp someone waits on, the one an agreement, a ruling or `deal tick --now`
// takes, therefore takes the tick again while such a book is left: StampRetries more times at most, StampRetryWait apart.
// What is still unstated after that is the caller's to say. The two are variables for tests only.
var (
	StampRetries   = 3
	StampRetryWait = 300 * time.Millisecond
)

// StampRetrying calls stamp at now() and again, up to StampRetries more times, while the stamp ticked and left a book
// unstated: the log `only` when it is not empty (a verb that needs that one book's fact), else any book. It returns the last
// result and how many times it retried.
func StampRetrying(ctx context.Context, now func() time.Time, only string, stamp func(time.Time) (evidencebook.TickResult, error)) (evidencebook.TickResult, int, error) {
	left := func(res evidencebook.TickResult) bool {
		if !res.Ticked {
			return false
		}
		if only == "" {
			return len(res.Unstated) > 0
		}
		_, ok := res.Unstated[only]
		return ok
	}
	res, err := stamp(now())
	retries := 0
	for err == nil && left(res) && retries < StampRetries {
		select {
		case <-ctx.Done():
			return res, retries, ctx.Err()
		case <-time.After(StampRetryWait):
		}
		retries++
		res, err = stamp(now())
	}
	return res, retries, err
}
