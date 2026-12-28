// SPDX-License-Identifier: Apache-2.0

// Whether the witness schedule is running (actionstate#2033): where it is, an
// ordinary purchase and opening a receipt send the witness nothing of their
// own.

package deal

import (
	"context"
	"strings"
	"time"
)

// scheduledSendTable holds, in the store's own database, when the schedule
// last reached each witness: another database starts with none.
const scheduledSendTable = `CREATE TABLE IF NOT EXISTS deal_scheduled_send (witness TEXT PRIMARY KEY, at TEXT NOT NULL)`

// recordScheduledSend keeps the time the witness took what the schedule sent
// (a tick nobody waited on). A stamp on demand is never recorded, so it cannot
// make a stopped schedule look alive.
func (s *dealSession) recordScheduledSend(ctx context.Context, at time.Time) error {
	if _, err := s.db.ExecContext(ctx, scheduledSendTable); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `INSERT INTO deal_scheduled_send (witness, at) VALUES (?, ?) ON CONFLICT(witness) DO UPDATE SET at = excluded.at`,
		s.p.Checkpoint.Endpoint+"\n"+s.p.Checkpoint.PublicKey, at.UTC().Format(time.RFC3339))
	return err
}

// scheduleRunning is whether the witness took a scheduled send within the last
// two intervals. Anything it cannot read is no: the send on demand is then
// used. A host member is always no: its sends are the host's, shared with
// other profiles (not covered by actionstate#2033).
func (s *dealSession) scheduleRunning(ctx context.Context, now time.Time) bool {
	if hostDir, err := joinedHost(s.p); err != nil || hostDir != "" {
		return false
	}
	cfg, err := dealCadenceOf(s.p)
	if err != nil {
		return false
	}
	// The schedule is the profile's: a send from any of its stores shows it
	// runs, so a new seller's store contacts no one off the schedule
	// (actionstate#3567).
	stores, _, err := s.readableStores(ctx)
	if err != nil {
		return false
	}
	for _, st := range stores {
		var sent string
		if err := st.db.QueryRowContext(ctx, `SELECT at FROM deal_scheduled_send WHERE witness = ?`,
			s.p.Checkpoint.Endpoint+"\n"+s.p.Checkpoint.PublicKey).Scan(&sent); err != nil {
			continue
		}
		if at, err := time.Parse(time.RFC3339, sent); err == nil && !now.Before(at) && now.Sub(at) <= 2*cfg.Interval+cfg.Jitter {
			return true
		}
	}
	return false
}

// quietTick is `deal tick --unless-scheduled` while the schedule runs: each
// live deal book gets its checkpoint, so its report can be made at once, and
// no tick is cut and no one is contacted.
func (s *dealSession) quietTick(ctx context.Context) (map[string]any, error) {
	c, p, err := s.cadenceOf(ctx)
	if err != nil {
		return nil, err
	}
	if err := s.coverLiveSteps(ctx, c); err != nil {
		return nil, err
	}
	live, err := c.Live(ctx)
	if err != nil {
		return nil, err
	}
	for _, logID := range live {
		if !strings.HasPrefix(logID, "deal/") {
			continue
		}
		// A legacy deal log opens as no book (coverLiveSteps).
		if id, ok := dealOfBook(logID); ok {
			if legacy, err := s.books().isLegacy(ctx, id); err != nil || legacy {
				if err != nil {
					return nil, err
				}
				continue
			}
		}
		book, err := s.shelf.Open(ctx, logID)
		if err != nil {
			return nil, err
		}
		if _, err := book.Checkpoint(ctx); err != nil {
			return nil, err
		}
	}
	out := map[string]any{"cadence_log": p.LogID, "state": "scheduled", "witnessed": false}
	last, ok, err := s.newestTick(ctx)
	if err != nil {
		return nil, err
	}
	if ok {
		out["due"] = last.DueNext.UTC().Format(time.RFC3339)
	}
	return out, nil
}
