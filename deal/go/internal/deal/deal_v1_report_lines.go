// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"slices"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// pendingRecordLines are, by row id, what a report says of a payment row whose
// check waits on the seller's record still saying pending (actionstate#713).
// latest is, by row id, the latest date of the named record the row's window
// hangs on. None of the lines says the payment failed: after the latest date
// the row is not reached, something missing and nothing contradicted.
func pendingRecordLines(w cli.Wording, rows []xdealv1.ReportRow, payments map[string]xdealv1.PaymentResult, latest map[string]string, asOf string) map[string]string {
	out := map[string]string{}
	for _, r := range rows {
		if payments[r.ID].Reason != xdealv1.ReasonPendingWindow {
			continue
		}
		// Every time here is YYYY-MM-DDTHH:MM:SSZ, which orders as text.
		switch {
		case r.WindowEnd != xdealv1.NotSet && asOf > r.WindowEnd:
			out[r.ID] = w.Line("report.pending_record.window_closed", nil)
		case r.WindowEnd != xdealv1.NotSet:
			out[r.ID] = w.Line("report.pending_record.fails_after", cli.V{"date": readInstant(r.WindowEnd)})
		case latest[r.ID] != "" && asOf > latest[r.ID]:
			out[r.ID] = w.Line("report.pending_record.never_started", cli.V{"date": readInstant(latest[r.ID])})
		default:
			out[r.ID] = w.Line("report.pending_record.open", nil)
		}
	}
	return out
}

// windowLatest is, by row id, the latest date of the named record the agreed
// offer's row hangs its window_end on.
func windowLatest(book xdealv1.ReportBook) map[string]string {
	out := map[string]string{}
	offer, ok := v1AgreedOffer(book)
	if !ok {
		return out
	}
	for _, r := range offer.TermsRows.Rows {
		if r.WindowEnd.After != "" {
			out[r.ID] = offer.TermsRows.Named[r.WindowEnd.After].Latest
		}
	}
	return out
}

// refundOwedLines say what was refunded and what was owed, for each refund of
// more than was owed after a cancellation fee (actionstate#743). Only the
// holder that checked the cancel has the fee, so only its report says it.
func (s *dealSession) refundOwedLines(ctx context.Context, w cli.Wording, dealID string) ([]string, error) {
	// The store is opened only where a cancel check stated a fee: a report of
	// any other deal reads nothing more than before.
	events, err := s.v1StoredEventsReadable(ctx, dealID)
	if err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(events, func(e sealedEvent) bool {
		ck := e.Event.Snapshot
		return ck != nil && ck.Action == "cancel" && ck.FeeMinor != nil && *ck.FeeMinor != 0
	}) {
		return nil, nil
	}
	st, err := s.v1Store(ctx)
	if err != nil {
		return nil, err
	}
	refunds, err := st.RefundsAboveOwed(ctx, dealID)
	if err != nil {
		return nil, libErr(err)
	}
	var lines []string
	for _, r := range refunds {
		lines = append(lines, w.Line("report.refund_above_owed", cli.V{"refunded": formatMoney(r.Refunded, r.Currency), "owed": formatMoney(r.Owed, r.Currency)}))
	}
	return slices.Compact(lines), nil
}
