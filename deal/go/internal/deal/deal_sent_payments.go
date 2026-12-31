package deal

// A payment recorded as sent is said wherever a deal's payments are asked for,
// whether or not the deal has started (actionstate#4564): a later session with
// only the book must not tell the person nothing was sent.

import (
	"context"
	"database/sql"
	"time"
)

// paymentsSent is one sentence for each payment the deal's records hold as
// sent, oldest first; with openOnly, only those with no result recorded.
func (s *dealSession) paymentsSent(ctx context.Context, dealID string, openOnly bool) (said []string, err error) {
	rows, err := s.db.QueryContext(ctx, `SELECT event_n, amount_minor, currency, leg_digest FROM deal_v1_sends WHERE deal_id=? AND reverses='' ORDER BY event_n`, dealID)
	if err != nil {
		return nil, err
	}
	type send struct {
		n, amount     int64
		currency, leg string
	}
	var sends []send
	for rows.Next() {
		var p send
		if err := rows.Scan(&p.n, &p.amount, &p.currency, &p.leg); err != nil {
			return nil, closeRows(rows, err)
		}
		if p.leg == "" || !openOnly {
			sends = append(sends, p)
		}
	}
	if err := closeRows(rows, rows.Err()); err != nil || len(sends) == 0 {
		return nil, err
	}
	// Who and when come from the deal's own steps; a step that cannot be read
	// leaves them unsaid, never the payment.
	events, _, err := s.v1ReadableSteps(ctx, dealID)
	if err != nil {
		return nil, err
	}
	for _, p := range sends {
		on, to, failed := "", "", false
		for _, se := range events {
			if int64(se.Event.N) == p.n {
				// A failed payment's act keeps no amount (failedActStep).
				failed = p.leg != "" && se.Event.Act != nil && se.Event.Act.AmountMinor == nil
				// Each payment's own payee: a later switch does not rename it.
				if name := actPayee(events, se.CapsuleID); name != "" {
					to = " to " + name
				}
				if at, err := time.Parse(time.RFC3339Nano, se.Event.At); err == nil {
					on = " on " + at.Local().Format("Jan 2, 2006")
				}
			}
		}
		if failed {
			continue
		}
		state := "its result is not recorded yet, so do not send it again"
		if p.leg != "" {
			state = "its result is recorded"
		}
		said = append(said, "A payment of "+spokenMoney(p.amount, p.currency)+to+" is recorded as sent"+on+"; "+state+".")
	}
	return said, nil
}

func closeRows(rows *sql.Rows, err error) error {
	if cerr := rows.Close(); err == nil {
		return cerr
	}
	return err
}
