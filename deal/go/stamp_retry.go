package deal

import (
	"context"
	"strings"
	"time"

	evidencebook "github.com/action-state-group/capsule-evidence/go/store"
)

// A stamp keeps a deal book it could not read because the book changed meanwhile without a fact (capsule-evidence
// TickResult.Unstated); a deal new at that stamp is then no entry of the card cut from it, and the card says all met
// (evidencebook#2597). A stamp someone waits on, the one an agreement, a ruling or `deal tick --now` takes, therefore
// takes the tick again while such a book is left: StampRetries more times at most, StampRetryWait apart. What is still
// unstated after that is the caller's to say (the tick's books_with_stale_status). Tests set both.
var (
	StampRetries   = 3
	StampRetryWait = 300 * time.Millisecond
)

// StatusChanging says whether a stamp left a book without a fact because the book changed while its status was read:
// the one failure a moment later can mend. A book that cannot be read at all is not tried again.
func StatusChanging(unstated map[string]string) bool {
	for _, why := range unstated {
		if strings.Contains(why, "busy; try again") || strings.Contains(why, "kept changing") {
			return true
		}
	}
	return false
}

// StampRetrying calls stamp at now() and again, up to StampRetries more times, while the stamp ticked and left a book
// unstated because it was changing. It returns the last result and how many times it retried.
func StampRetrying(ctx context.Context, now func() time.Time, stamp func(time.Time) (evidencebook.TickResult, error)) (evidencebook.TickResult, int, error) {
	res, err := stamp(now())
	retries := 0
	for err == nil && res.Ticked && StatusChanging(res.Unstated) && retries < StampRetries {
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
