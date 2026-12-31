// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// An offer may list the same payment twice ($40 and $40). Everything here is
// about such a deal: which of its payments a pay check is for, and that none
// is made beyond the ones listed (actionstate#3898).

// ruleListedPaymentNone is the hold on a payment that matches no unpaid
// payment of such an offer. No yes goes past it.
const ruleListedPaymentNone = "listed_payment_none"

// listedDue is one payment the offer has the buyer make. The payments made fill
// the rows of their amount and currency from the first on.
type listedDue struct {
	amount   int64
	currency string
	taken    bool
	unknown  bool // taken by a payment whose result is not known
}

func (r listedDue) is(amount int64, currency string) bool {
	return r.amount == amount && strings.EqualFold(r.currency, currency)
}

// listedRows are the buyer's payments of an offer, read as the engine reads
// them (guard/listed_payments.go): a row that is no payment is left out.
func listedRows(prop *xdealv1.ProposeBody) []listedDue {
	var rows []listedDue
	for _, r := range prop.TermsRows.Rows {
		var owed struct {
			AmountMinor *int64 `json:"amount_minor"`
			Currency    string `json:"currency"`
		}
		if r.OwedBy == xdealv1.RoleBuyer && json.Unmarshal(r.Owed, &owed) == nil && owed.AmountMinor != nil && owed.Currency != "" {
			rows = append(rows, listedDue{amount: *owed.AmountMinor, currency: owed.Currency})
		}
	}
	return rows
}

// paidCurrency is the currency a payment of the deal is sealed in: the check's
// own, else the one the deal opened with (checkBody in deal_profile.go).
func paidCurrency(events []sealedEvent, pay *dealSnapshot) string {
	opened := ""
	if len(events) > 0 && events[0].Event.Open != nil {
		opened = events[0].Event.Open.Terms.Currency
	}
	return snapshotCurrency(pay, opened)
}

// listsTwice is whether rows hold a payment of this amount two or more times,
// its currency written alike, as the engine compares it.
func listsTwice(rows []listedDue, amount int64, currency string) bool {
	n := 0
	for _, r := range rows {
		if r.amount == amount && r.currency == currency {
			n++
		}
	}
	return n > 1
}

// listedPayment is what the card of the buyer's payment snap says of it when the
// agreed offer lists a payment twice: which one it is and what is left. Where no
// listed payment is left for it, stop says why. self is the check's own digest,
// "" before it has one. For every other deal said is nil and stop is "".
func (s *dealSession) listedPayment(ctx context.Context, dealID string, events []sealedEvent, snap dealSnapshot, self string) (said *string, stop string, err error) {
	if !s.v1 || snap.Action != "pay" || snap.AmountMinor == nil || dealRole(events) != dealRoleBuyer {
		return nil, "", nil
	}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil || d.OwnAgreementID == "" {
		return nil, "", err
	}
	_, _, _, offer := s.offerAgreedTo(ctx, dealID)
	if offer == nil {
		// At the check (no digest yet) the pay gate says the agreement cannot be
		// read and holds the payment (actionstate#4552). The check is marked
		// with an empty statement: it could not say which listed payment it is,
		// so once the offer is read again it sends no payment listed twice. At
		// the send they cannot be counted, so it is refused.
		if self == "" {
			return new(string), "", nil
		}
		return nil, "", fmt.Errorf("%w: deal %s: the offer you agreed to cannot be read, so its payments cannot be counted", cli.ErrConflict, dealID)
	}
	rows := listedRows(offer)
	if !slices.ContainsFunc(rows, func(r listedDue) bool { return listsTwice(rows, r.amount, r.currency) }) {
		return nil, "", nil
	}
	currency := paidCurrency(events, &snap)
	if currency == "" {
		return nil, "", cli.InputError("this offer lists the same payment more than once, and neither the check nor the deal names the currency. The check says it in terms.currency")
	}
	if err := s.fillListed(ctx, d, dealID, events, self, rows); err != nil {
		return nil, "", err
	}
	w, _ := cli.ActiveWording(s.p)
	line, stop := sayListed(w, rows, *snap.AmountMinor, currency)
	return &line, stop, nil
}

// checkedBeforeAgreed is whether a check of this time came before the deal's
// agreement, so its card could not say which payment of the offer it is. The
// times are whole seconds: the same second counts as before.
func (s *dealSession) checkedBeforeAgreed(ctx context.Context, dealID, at string) bool {
	_, agreed, _, _ := s.offerAgreedTo(ctx, dealID)
	return at <= agreed
}

// listedSent are the payments sent on the deal, by the check each was sent on,
// as their sealed "payment sent" records commit to them. One that cannot be
// shown from what is sealed stops the payment, as it stops the deal's total.
func (s *dealSession) listedSent(ctx context.Context, dealID string) (map[string]*sealedPayment, error) {
	deals, err := s.sealedDeals(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string]*sealedPayment{}
	d := deals[dealID]
	if d == nil {
		return out, nil
	}
	if len(d.unshown) > 0 {
		u := d.unshown[0]
		return nil, sealedRefusal(&dealapi.AlteredError{RecordID: u.recordID, Kind: dealapi.AlteredKind("act"), DealID: dealID, Missing: u.missing, Total: true})
	}
	for _, p := range d.payments {
		if p.action == "pay" {
			out[p.check] = p
		}
	}
	return out, nil
}

// listedSentSince is whether a payment of snap's amount and currency was sent
// after verdict, the record of its check's verdict, by the journal's order:
// what that check said of which listed payment this is no longer holds.
func (s *dealSession) listedSentSince(ctx context.Context, dealID string, events []sealedEvent, verdict string, snap dealSnapshot, self string) (bool, error) {
	sent, err := s.listedSent(ctx, dealID)
	if err != nil || snap.AmountMinor == nil {
		return false, err
	}
	journal, err := s.sealedJournal(ctx)
	if err != nil {
		return false, err
	}
	checked := journal[verdict].seq
	currency := paidCurrency(events, &snap)
	for check, p := range sent {
		if check == self || !strings.EqualFold(p.currency, currency) {
			continue
		}
		// A record not yet appended has no place: it counts as later.
		if p.seq != 0 && p.seq < checked {
			continue
		}
		if slices.ContainsFunc(events, func(se sealedEvent) bool {
			pay := se.Event.Snapshot
			return se.Digest == check && pay != nil && pay.AmountMinor != nil && *pay.AmountMinor == *snap.AmountMinor
		}) {
			return true, nil
		}
	}
	return false, nil
}

// fillListed marks the rows the deal's payments so far take, one for each check a
// payment was made on. The payer's leg decides, also when a stopped run left its
// send open: a failed one takes no row, a pending one is not known. A send with
// no leg is not known either. A refund's leg takes none; one still with no leg
// takes a row until its leg is recorded. A payment made as a remedy takes one
// like any other, since its send does not say that it is one. Neither a check's
// yes nor anything the seller says takes a row.
func (s *dealSession) fillListed(ctx context.Context, d *v1Deal, dealID string, events []sealedEvent, self string, rows []listedDue) error {
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return err
	}
	legs := map[string]string{} // check digest to its latest leg's status, "" for a refund
	for i, r := range book {
		b, ok := settleOf(r)
		if !ok || b.Leg != xdealv1.LegPayer || b.Check == nil {
			continue
		}
		var m struct {
			Status string `json:"status"`
		}
		raw, err := s.ownSettleMember(ctx, d, i+1)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &m); err != nil || m.Status == "" {
			return fmt.Errorf("%w: the payment at %d of the deal book has no status that reads", cli.ErrConflict, i+1)
		}
		if b.Reverses != nil {
			m.Status = ""
		}
		legs[b.Check.Digest] = m.Status
	}
	sent, err := s.listedSent(ctx, dealID)
	if err != nil {
		return err
	}
	for _, se := range events {
		pay := se.Event.Snapshot
		if pay == nil || pay.AmountMinor == nil || se.Digest == self {
			continue
		}
		p := sent[se.Digest]
		status, closed := legs[se.Digest]
		if closed && (status == "" || status == legFailed) || !closed && p == nil {
			continue
		}
		cur := paidCurrency(events, pay)
		if p != nil && p.currency != "" {
			cur = p.currency
		}
		if i := slices.IndexFunc(rows, func(r listedDue) bool { return !r.taken && r.is(*pay.AmountMinor, cur) }); i >= 0 {
			rows[i].taken, rows[i].unknown = true, status != legSettled
		}
	}
	return nil
}

// sayListed is what listedPayment says of a payment of this amount, given what
// the rows hold.
func sayListed(w cli.Wording, rows []listedDue, amount int64, currency string) (said, stop string) {
	of, paid, open := 0, 0, 0
	left, unpaid, sameCurrency := int64(0), 0, true
	var listed, unknown []string
	started := map[string]int{}
	for _, r := range rows {
		money := spokenMoney(r.amount, r.currency)
		listed = append(listed, money)
		if r.taken && r.unknown {
			if started[money]++; started[money] == 1 {
				unknown = append(unknown, money)
			}
		}
		if r.is(amount, currency) {
			of++
			if r.taken && r.unknown {
				open++
			} else if r.taken {
				paid++
			}
		}
		if !r.taken {
			unpaid++
			left += r.amount
			sameCurrency = sameCurrency && strings.EqualFold(r.currency, currency)
		}
	}
	v := cli.V{"amount": spokenMoney(amount, currency), "of": fmt.Sprint(of), "paid": fmt.Sprint(paid), "open": fmt.Sprint(open), "listed": listWords(listed, "and")}
	switch {
	case of == 0:
		return "", w.Line("card.listed.none.not_listed", v)
	case paid+open == of && open > 0:
		return "", w.Line("card.listed.none.unknown", v)
	case paid+open == of && of == 1:
		return "", w.Line("card.listed.none.one_paid", v)
	case paid+open == of && of == 2:
		return "", w.Line("card.listed.none.both_paid", v)
	case paid+open == of:
		return "", w.Line("card.listed.none.all_paid", v)
	}
	v["n"], v["left"] = fmt.Sprint(paid+open+1), spokenMoney(left-amount, currency)
	last := unpaid == 1
	var lines []string
	switch {
	case of == 1: // the card's amount says which payment it is
	case last:
		lines = append(lines, w.Line("card.listed.balance", v))
	default:
		lines = append(lines, w.Line("card.listed.part", v))
	}
	for _, money := range unknown {
		key := "card.listed.earlier_unknown"
		if started[money] > 1 {
			key += ".more"
		}
		lines = append(lines, w.Line(key, cli.V{"amount": money, "n": fmt.Sprint(started[money])}))
	}
	switch {
	case of == 1:
	case last && len(unknown) == 0:
		lines = append(lines, w.Line("card.listed.last", v))
	case !last && sameCurrency:
		lines = append(lines, w.Line("card.listed.left", v))
	}
	return strings.Join(lines, " "), ""
}
