package deal

import (
	"fmt"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A payment is sent on a current check only: the
// newest one of that payment, within the time it says it stays current.

// refuseOldCheck refuses a send on the check whose snapshot digest is
// checkDigest when a newer check of the same payment is on record, or when the
// check has gone stale: its time is counted from the check, or, when it asked,
// from the person's yes to it. Two checks are of the same payment when they are of
// this deal and name the same payment_ref, or either names none.
func refuseOldCheck(events []sealedEvent, checkDigest string, now time.Time) error {
	var sent *dealSnapshot
	var snapshotID string
	// The later checks of the same payment, by their snapshot: a check counts
	// once its own verdict is on record.
	later := map[string]bool{}
	replacedBy, until, id := "", "", ""
	// A check that asked waits for its answer: stays is how long it stays
	// current, counted then from the yes.
	var stays time.Duration
	for _, se := range events {
		switch e := se.Event; {
		case e.Snapshot != nil:
			if se.Digest == checkDigest {
				sent, snapshotID = e.Snapshot, se.CapsuleID
			} else if sent != nil && e.Snapshot.Action == sent.Action && samePayment(*sent, *e.Snapshot) {
				later[se.CapsuleID] = true
			}
		case e.Check != nil:
			switch {
			case e.Check.Snapshot == snapshotID:
				id, until = se.CapsuleID, cli.FirstNonEmpty(e.Check.ValidUntil, e.Check.SendBy)
				if e.Check.Verdict != "pass" {
					stays = time.Duration(e.Check.StaysSeconds) * time.Second
				}
			case later[e.Check.Snapshot]:
				replacedBy = se.CapsuleID
			}
		// The first yes that was applied: one repeated, or not applied, adds no
		// time.
		case e.Approval != nil && id != "" && e.Approval.Check == id && e.Approval.Proceed && e.Approval.Reason == "" && stays > 0:
			if at, err := time.Parse(time.RFC3339, se.Event.At); err == nil {
				until, stays = at.Add(stays).UTC().Format(time.RFC3339), 0
			}
		}
	}
	if replacedBy != "" {
		return cli.InputError(fmt.Sprintf("a newer check of this payment replaced this one: use check %s, with the person's answer if it asked, or run deal check again. Nothing was sent", replacedBy))
	}
	// A check sealed before checks said how long they stay current asks to be
	// run again.
	at, err := time.Parse(time.RFC3339, until)
	if err != nil {
		return cli.InputError("this check states no time limit: run deal check again before paying. Nothing was sent")
	}
	if now.After(at) {
		return cli.InputError("this check went stale at " + until + ": run deal check again before paying. Nothing was sent")
	}
	return nil
}

func samePayment(a, b dealSnapshot) bool {
	x, y := strings.TrimSpace(a.PaymentRef), strings.TrimSpace(b.PaymentRef)
	return x == "" || y == "" || x == y
}
