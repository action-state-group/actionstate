// SPDX-License-Identifier: Apache-2.0

// A deal whose stored payment state does not match its sealed records leaves
// the spending total unknown. A new payment then asks the person, as one over
// a limit does.

package deal

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// totalWindow is how long after a deal's sealed payment its mismatch leaves
// the total unknown: the span the rules' history reads.
const totalWindow = cli.RulesHistoryDays * 24 * time.Hour

// ruleTotalUnknown is the difference that asks because the total cannot be
// worked out.
const ruleTotalUnknown = "total_unknown"

// totalUnknown is the payments that leave the total unknown: the deals other
// than dealID with a payment sealed as sent inside the window whose stored
// state does not match it. ids name those deals and until is when the last of
// them leaves the window. None where nothing holds a limit (holdsALimit).
func (s *dealSession) totalUnknown(ctx context.Context, dealID string) (ids []string, until time.Time, err error) {
	if !s.holdsALimit() {
		return nil, until, nil
	}
	stores, _, err := s.readableStores(ctx)
	if err != nil {
		return nil, until, err
	}
	for _, store := range stores {
		// A store with no deal yet, a new seller's, holds no payment.
		var deals int
		if err := store.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='deal_v1_events'`).Scan(&deals); err != nil {
			return nil, until, err
		}
		if deals == 0 {
			continue
		}
		// A write that was interrupted is finished first: it is no mismatch.
		if _, err := store.reconcileAllV1(ctx); err != nil {
			return nil, until, err
		}
		sent, err := store.sentLately(ctx)
		if err != nil {
			return nil, until, err
		}
		for deal, at := range sent {
			if deal == dealID {
				continue
			}
			mismatched, err := store.paymentsMismatch(ctx, deal)
			if err != nil {
				return nil, until, err
			}
			if !mismatched {
				continue
			}
			ids = append(ids, deal)
			if end := at.Add(totalWindow); end.After(until) {
				until = end
			}
		}
	}
	slices.Sort(ids)
	return ids, until, nil
}

// holdsALimit is that payments are held to a limit here: by a rules checker,
// or by a pinned check plugin, which is given the rules' history.
func (s *dealSession) holdsALimit() bool {
	return len(s.p.RulesChecker.Command) > 0 || s.contract != nil
}

// paymentsMismatch is that the deal's stored payment state does not match its
// sealed "payment sent" records. It compares only those, so nothing else wrong
// with the deal can hide it.
func (s *dealSession) paymentsMismatch(ctx context.Context, dealID string) (bool, error) {
	steps, err := s.storedSteps(ctx, dealID)
	if err != nil {
		return false, err
	}
	journal, err := s.sealedJournal(ctx)
	if err != nil {
		return false, err
	}
	// Every payment sealed as sent is still a step of the deal.
	for digest, r := range journal {
		if r.dealID == dealID && sentCommitment(r) != "" &&
			!slices.ContainsFunc(steps, func(st storedStep) bool { return st.digest == digest }) {
			return true, nil
		}
	}
	events := make([]sealedEvent, len(steps))
	for i, st := range steps {
		// One that cannot be read is left empty, and matches no send.
		events[i] = sealedEvent{CapsuleID: v1EventID(dealID, st.n), Digest: st.digest}
		if err := json.Unmarshal([]byte(st.local), &events[i].Event); err != nil {
			events[i].Event = dealEvent{}
		}
	}
	// The rules' history picks its payments by the step's kind.
	for i, st := range steps {
		if sentCommitment(journal[st.digest]) != "" && st.kind != "act" && !ownNote(events[i].Event, journal[st.digest]) {
			return true, nil
		}
	}
	err = s.sentAsSealed(ctx, dealID, steps, events, journal)
	var refusal *alteredRefusal
	if errors.As(err, &refusal) {
		return true, nil
	}
	return false, err
}

// sentLately is when each deal's last payment inside the window was sealed as
// sent, by the sealed record's own time.
func (s *dealSession) sentLately(ctx context.Context) (map[string]time.Time, error) {
	journal, err := s.sealedJournal(ctx)
	if err != nil {
		return nil, err
	}
	records, err := s.v1JournalRecords(ctx)
	if err != nil {
		return nil, err
	}
	now := cli.Clock()
	out := map[string]time.Time{}
	for _, r := range records {
		if sentCommitment(journal[r.digest]) == "" {
			continue
		}
		at, err := time.Parse(time.RFC3339, r.rec.Block.At)
		if err != nil || !now.Before(at.Add(totalWindow)) {
			continue
		}
		if at.After(out[r.rec.Block.DealID]) {
			out[r.rec.Block.DealID] = at
		}
	}
	return out, nil
}

// totalUnknownLine is what the card says when the total is unknown.
func totalUnknownLine(w cli.Wording, until time.Time) string {
	return w.Line("card.why.total_unknown", cli.V{"date": until.Format("2 January")})
}
