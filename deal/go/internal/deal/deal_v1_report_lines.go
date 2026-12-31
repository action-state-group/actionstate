// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"slices"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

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
