package deal

// A payment recorded as sent is said wherever a deal's payments are asked for,
// whether or not the deal has started (actionstate#4564): a later session with
// only the book must not tell the person nothing was sent.

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// paymentsSent is one sentence for each payment the deal's records hold a
// send of, oldest first. With openOnly a settled one is left to its row. "Is
// recorded as sent" stands on a send with no result whose own step reads, or
// on a settled result's record; a failed one is said as failed; anything else
// is a send that was started.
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
		sends = append(sends, p)
	}
	if err := closeRows(rows, rows.Err()); err != nil || len(sends) == 0 {
		return nil, err
	}
	// Who and when come from the deal's own steps.
	events, _, err := s.v1ReadableSteps(ctx, dealID)
	if err != nil {
		return nil, err
	}
	results, err := s.ownLegStatuses(ctx, dealID)
	if err != nil {
		return nil, err
	}
	for _, p := range sends {
		on, to, read := "", "", false
		for _, se := range events {
			if int64(se.Event.N) == p.n && se.Event.Act != nil {
				read = true
				// Each payment's own payee: a later switch does not rename it.
				if name := actPayee(events, se.CapsuleID); name != "" {
					to = " to " + name
				}
				if at, err := time.Parse(time.RFC3339Nano, se.Event.At); err == nil {
					on = " on " + at.Local().Format("Jan 2, 2006")
				}
			}
		}
		status := results[p.leg]
		what := spokenMoney(p.amount, p.currency) + to
		switch {
		// Said always: a listed row need not show it, and then it would look like none.
		case status == dealapi.LegFailed:
			said = append(said, "A send of "+what+on+" is recorded as failed.")
		// A settled record shows the send even where the step does not read.
		case (p.leg == "" && !read) || (p.leg != "" && status != dealapi.LegSettled):
			said = append(said, "A send of "+what+" was started"+on+"; its result isn't known. Check the payment service or account it was sent from before sending it again.")
		case p.leg == "":
			said = append(said, "A payment of "+what+" is recorded as sent"+on+"; its result is not recorded yet. Check the payment service or account it was sent from before sending it again.")
		case !openOnly:
			said = append(said, "A payment of "+what+" is recorded as sent"+on+" and as settled.")
		}
	}
	return said, nil
}

// ownLegStatuses is each of the holder's own settlement records' status, by
// the record's digest; a record that cannot be read has none.
func (s *dealSession) ownLegStatuses(ctx context.Context, dealID string) (map[string]string, error) {
	out := map[string]string{}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil || d.OwnLogID == "" {
		return out, err
	}
	if books, err := s.shelf.Books(ctx); err != nil || !slices.Contains(books, d.OwnLogID) {
		return out, err
	}
	// A result read from a damaged book would be told as a fact: none is, and
	// each payment's is then not known.
	if err := s.ownAsSealed(ctx, d); isDamage(err) {
		return out, nil
	} else if err != nil {
		return nil, err
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return nil, err
	}
	for i, r := range book {
		if _, ok := settleOf(r); !ok {
			continue
		}
		digest, err := xdealv1.Digest(r)
		if err != nil {
			return nil, err
		}
		raw, err := s.ownSettleMember(ctx, d, i+1)
		if err != nil {
			continue
		}
		var m struct {
			Status string `json:"status"`
		}
		if json.Unmarshal(raw, &m) == nil {
			out[digest] = m.Status
		}
	}
	return out, nil
}

func closeRows(rows *sql.Rows, err error) error {
	if cerr := rows.Close(); err == nil {
		return cerr
	}
	return err
}
