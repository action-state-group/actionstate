// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// A cancellation fee is the buyer's only when the buyer cancelled
// (actionstate#743). The record that says so is the seller's own statement
// accepting the buyer's cancel request (PROFILE §5), in the seller's book
// before the cancel check, and that request, which the seller holds. A cancel check that states no fee refunds in full
// whoever cancelled, so nothing is asked of it.

// feeRefund is what a cancel check that states a fee refunds when the buyer
// cancelled: the cancelled amount (amount_minor, or cancelled_amount_minor)
// and that amount less the fee. ok is false for any other check.
func feeRefund(cb *xdealv1.CheckBody) (full, net int64, ok bool) {
	if cb == nil || cb.Action != "cancel" || cb.FeeMinor == nil || *cb.FeeMinor == 0 {
		return 0, 0, false
	}
	amount := cb.AmountMinor
	if amount == nil {
		amount = cb.CancelledAmountMinor
	}
	if amount == nil {
		return 0, 0, false
	}
	return *amount, *amount - *cb.FeeMinor, true
}

// acceptedCancels counts the buyer's cancel requests that the holder holds
// and that its statements, sealed no later than at, accept: a request accepted
// twice counts once, and a statement naming a request nobody holds not at all.
func (s *Store) acceptedCancels(ctx context.Context, dealID string, book []xdealv1.Record, at string) (int, error) {
	by, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return 0, err
	}
	accepted := map[string]bool{}
	for _, r := range book {
		st, ok := statementOf(r)
		if !ok || st.Names == nil || st.Names.CancelRequest == nil || st.Answer != "accepted" {
			continue
		}
		t, err := time.Parse(time.RFC3339, r.Block.At)
		if err != nil {
			return 0, err
		}
		if t.After(by) {
			continue
		}
		digest := st.Names.CancelRequest.Digest
		req, found, err := xdealv1.HeldStatement(ctx, s.cfg.Shelf, dealID, digest)
		if err != nil {
			return 0, err
		}
		if found && req.CancelRequest {
			accepted[digest] = true
		}
	}
	return len(accepted), nil
}

// buyerCancelled says whether an accepted cancel request is left for the
// refund of check: one request covers one refund with a fee, so the refunds
// of the other cancel checks sent less their fee, and not failed, use one
// each. A refund of the whole amount took no fee and uses none.
func (s *Store) buyerCancelled(ctx context.Context, a *actDeal, check string) (bool, error) {
	journal, err := s.DealJournal(ctx, a.d.DealID)
	if err != nil {
		return false, err
	}
	at, used := "", 0
	for _, r := range journal {
		if r.Block.RecordType != xdealv1.TypeCheck {
			continue
		}
		cb, ok := checkOf(r)
		if !ok {
			continue
		}
		_, net, fee := feeRefund(cb)
		if !fee {
			continue
		}
		d, err := xdealv1.Digest(r)
		if err != nil {
			return false, err
		}
		if d == check {
			at = r.Block.At
			continue
		}
		send, err := s.SendOf(ctx, a.d.DealID, d)
		if err != nil {
			return false, err
		}
		if send == nil || send.Reverses == "" || send.AmountMinor != net {
			continue
		}
		if send.Leg != "" {
			failed, err := s.chainFailed(ctx, a.d, a.book, send.Leg)
			if err != nil {
				return false, err
			}
			if failed {
				continue
			}
		}
		used++
	}
	if at == "" {
		return false, nil
	}
	accepted, err := s.acceptedCancels(ctx, a.d.DealID, a.book, at)
	return accepted > used, err
}

// lessFee says whether act, a refund on a cancel check that states a fee,
// may settle the amount less that fee: the holder's book held an accepted
// cancel request by the time of the check.
func (s *Store) lessFee(ctx context.Context, dealID string, act xdealv1.Record) (bool, error) {
	b, ok := settleOf(act)
	if !ok || b.Reverses == nil || b.Check == nil {
		return false, nil
	}
	journal, err := s.DealJournal(ctx, dealID)
	if err != nil {
		return false, err
	}
	for _, r := range journal {
		cb, ok := checkOf(r)
		if !ok {
			continue
		}
		if _, _, fee := feeRefund(cb); !fee {
			continue
		}
		if d, err := xdealv1.Digest(r); err != nil {
			return false, err
		} else if d != b.Check.Digest {
			continue
		}
		_, book, err := s.agreedDeal(ctx, dealID)
		if err != nil {
			return false, err
		}
		n, err := s.acceptedCancels(ctx, dealID, book, r.Block.At)
		return n > 0, err
	}
	return false, nil
}

// refundWithFee is the amount of a refund on check, a cancel check that
// states a fee (actionstate#743). When the buyer cancelled it is the amount
// less the fee. Otherwise who bears the fee is not recorded: nothing new is
// sent, and a refund sent before keeps the amount its send recorded,
// unchecked.
func (s *Store) refundWithFee(ctx context.Context, a *actDeal, check string, full, net int64, sending bool) (amount *int64, notChecked bool, err error) {
	if !sending {
		send, err := s.SendOf(ctx, a.d.DealID, check)
		if err != nil {
			return nil, false, err
		}
		if send != nil {
			if send.AmountMinor == net {
				return &net, false, nil
			}
			buyer, err := s.buyerCancelled(ctx, a, check)
			return &full, !buyer, err
		}
		return &full, true, nil
	}
	buyer, err := s.buyerCancelled(ctx, a, check)
	switch {
	case err != nil:
		return nil, false, err
	case buyer && net <= 0:
		return nil, false, fieldError("check", " "+check+" states a cancellation fee at least as large as the cancelled amount, and the buyer cancelled: nothing is owed back, so no refund is sent (evidencebook#743)")
	case buyer:
		return &net, false, nil
	case refundFeeGuard:
		return nil, false, fieldError("check", " "+check+" states a cancellation fee, and the record does not say who bears it: no accepted cancel request says the buyer cancelled, so no refund is sent for it. If the buyer asked, have them send a cancel request, accept it, then check the cancel again. Or refund in full: check the cancel again with no fee (evidencebook#743)")
	}
	return &full, false, nil
}

func checkOf(r xdealv1.Record) (*xdealv1.CheckBody, bool) {
	switch b := r.Body.(type) {
	case *xdealv1.CheckBody:
		return b, true
	case xdealv1.CheckBody:
		return &b, true
	}
	return nil, false
}

func statementOf(r xdealv1.Record) (*xdealv1.StatementBody, bool) {
	switch b := r.Body.(type) {
	case *xdealv1.StatementBody:
		return b, true
	case xdealv1.StatementBody:
		return &b, true
	}
	return nil, false
}

// RefundAboveOwed is a refund, settled, of more than was owed after a
// cancellation fee.
type RefundAboveOwed struct {
	Refunded, Owed int64
	Currency       string
}

// RefundsAboveOwed lists the holder's settled refunds that gave back more
// than the cancel check's amount less its fee, where the buyer cancelled: no
// fault, and a reader shows both sums (actionstate#743).
func (s *Store) RefundsAboveOwed(ctx context.Context, dealID string) ([]RefundAboveOwed, error) {
	journal, err := s.DealJournal(ctx, dealID)
	if err != nil {
		return nil, err
	}
	var out []RefundAboveOwed
	for _, r := range journal {
		cb, ok := checkOf(r)
		if !ok {
			continue
		}
		_, net, fee := feeRefund(cb)
		if !fee {
			continue
		}
		d, err := xdealv1.Digest(r)
		if err != nil {
			return nil, err
		}
		send, err := s.SendOf(ctx, dealID, d)
		if err != nil {
			return nil, err
		}
		if send == nil || send.Reverses == "" || send.Leg == "" || send.AmountMinor <= max(net, 0) {
			continue
		}
		deal, book, err := s.agreedDeal(ctx, dealID)
		if err != nil {
			return nil, err
		}
		settled := false
		for _, seq := range chainTips(book, send.Leg) {
			status, err := s.legStatusAt(ctx, deal, seq)
			if err != nil {
				return nil, err
			}
			settled = settled || status == LegSettled
		}
		if !settled {
			continue
		}
		accepted, err := s.acceptedCancels(ctx, dealID, book, r.Block.At)
		if err != nil {
			return nil, err
		}
		if accepted > 0 {
			out = append(out, RefundAboveOwed{Refunded: send.AmountMinor, Owed: max(net, 0), Currency: send.Currency})
		}
	}
	return out, nil
}
