// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/actionstate/deal/go/rowstatus"
)

// settledRowNote is what `deal report` says beside the deal's one payment row
// while it reads not_due although the holder recorded its payment as settled
// for the whole amount owed (actionstate#4560): the payment is done, and what
// is open is how it went. "" and no row in every other case. The report's own
// values stay as they are.
func (s *dealSession) settledRowNote(ctx context.Context, d *v1Deal, snap xdealv1.ReportSnapshot) (row, note string, err error) {
	var r *xdealv1.ReportRow
	for i := range snap.Report.Rows {
		// Every row a leg could have been settled for (paymentRow in settle.go),
		// also one the report itself can't recompute.
		var owed struct {
			AmountMinor *int64 `json:"amount_minor"`
			Currency    string `json:"currency"`
		}
		if json.Unmarshal(snap.Report.Rows[i].Owed, &owed) != nil || owed.AmountMinor == nil || owed.Currency == "" {
			continue
		}
		if r != nil {
			return "", "", nil // which of them a payment is for can't be told
		}
		r = &snap.Report.Rows[i]
	}
	if r == nil {
		return "", "", nil
	}
	if _, checked := snap.Payments[r.ID]; !checked && snap.PaymentsNotRun[r.ID] == "" {
		return "", "", nil
	}
	if r.Status != rowstatus.NotDue || r.OwedBy != agreementRole(snap.Book.Agreement) {
		return "", "", nil
	}
	if p := snap.Payments[r.ID]; p.Check == xdealv1.PaymentFail || len(p.Excluded) > 0 || len(p.NotChecked) > 0 {
		return "", "", nil
	}
	var owed struct {
		AmountMinor int64  `json:"amount_minor"`
		Currency    string `json:"currency"`
	}
	if json.Unmarshal(r.Owed, &owed) != nil || owed.AmountMinor <= 0 {
		return "", "", nil
	}
	if open, err := s.paymentInFlight(ctx, d.DealID); err != nil || open {
		return "", "", err
	}
	rail, ok, err := s.oneSettledPayment(ctx, d, owed.AmountMinor, owed.Currency)
	if err != nil || !ok {
		return "", "", err
	}
	what, moved := "this payment", ""
	if rail == xdealv1.RailSimulated {
		what, moved = "this test payment", ", and no money moved"
	}
	note = what + " is recorded as settled: " + spokenMoney(owed.AmountMinor, owed.Currency) + ", the whole amount owed on this line" + moved +
		". Nothing is left to pay on it. not_due only means that "
	if snap.Report.RestsOn.Counterparty != nil && r.WindowEnd != "" && r.WindowEnd != xdealv1.NotSet {
		note += "either side can still report a problem with the payment until " + readInstant(r.WindowEnd)
	} else {
		note += "how the payment went is still open"
	}
	return r.ID, note, nil
}

// oneSettledPayment is whether the holder's book holds one payment in force,
// settled, of exactly this amount, and no other leg: no refund, remedy, or
// leg that is pending, failed or reversed. It gives the payment's rail.
func (s *dealSession) oneSettledPayment(ctx context.Context, d *v1Deal, minor int64, currency string) (rail string, ok bool, err error) {
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return "", false, err
	}
	replaced := map[string]bool{}
	for _, r := range book {
		if b, ok := settleOf(r); ok && b.Supersedes != nil {
			replaced[b.Supersedes.Digest] = true
		}
	}
	found := false
	for i, r := range book {
		b, ok := settleOf(r)
		if !ok {
			continue
		}
		digest, err := xdealv1.Digest(r)
		if err != nil {
			return "", false, err
		}
		if replaced[digest] {
			continue
		}
		if found || b.Leg != xdealv1.LegPayer || b.Reverses != nil || b.RemedyFor != nil {
			return "", false, nil
		}
		member, err := s.ownSettleMember(ctx, d, i+1)
		if err != nil {
			return "", false, err
		}
		var m struct {
			Status string           `json:"status"`
			Amount settlementAmount `json:"amount"`
		}
		if json.Unmarshal(member, &m) != nil || m.Status != legSettled || !strings.EqualFold(m.Amount.AssetCode, currency) {
			return "", false, nil
		}
		scale, known := dealprofile.AssetScale(currency)
		if at, ok := m.Amount.scale(); !known || !ok || at != int64(scale) || m.Amount.Value != strconv.FormatInt(minor, 10) {
			return "", false, nil
		}
		found, rail = true, b.Rail
	}
	return rail, found, nil
}
