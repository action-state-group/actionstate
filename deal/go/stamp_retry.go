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

// StampRetrying calls stamp at now() and again, up to StampRetries more times, while the stamp ticked, left a book unstated and
// the verb's own need is not met (done, nil for none: a verb that needs one book's fact says when it has it, so another
// book that stays busy costs it nothing). A cancelled wait, or a retry that fails, returns the stamp already taken with no
// error: it committed, and the caller still records what it left unstated. It returns the last result and how many times it retried.
func StampRetrying(ctx context.Context, now func() time.Time, done func() bool, stamp func(time.Time) (evidencebook.TickResult, error)) (evidencebook.TickResult, int, error) {
	left := func(res evidencebook.TickResult) bool {
		return res.Ticked && len(res.Unstated) > 0 && (done == nil || !done())
	}
	res, err := stamp(now())
	retries := 0
	for err == nil && left(res) && retries < StampRetries {
		select {
		case <-ctx.Done():
			return res, retries, nil
		case <-time.After(StampRetryWait):
		}
		retries++
		next, nerr := stamp(now())
		if nerr != nil { // the retry is best effort: the stamp already taken stands, and the caller records what it left unstated
			return res, retries, nil
		}
		res = next
	}
	return res, retries, err
}
