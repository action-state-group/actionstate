// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"slices"
	"strings"
	"time"

	dealapi "github.com/action-state-group/actionstate/deal/go"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A per-order limit is for the deal's payments together (actionstate#4386):
// one deal is one order, with one agreement. What a payment's own reference
// says is the agent's text, so a second order on the same deal is counted
// too, and asks.

// sentSeen marks, in an over_limit difference's Seen, a payment that had not
// failed when the check counted it. A failed one is listed by its bare step
// id, the form the failed_payment_before re-check reads, so a payment that
// fails after the check is still asked about.
const sentSeen = "sent:"

// sentSoFar are the payments already sent on one deal, by what became of each.
// Each amount is the one its sealed "payment sent" record commits to. A
// payment recorded as failed counts: that is the agent's word only
// (actionstate#3587).
type sentSoFar struct {
	pending, paid, failed int64
	// failedCount and failedAt describe the failed ones; failedAt is read
	// only when there is one.
	failedCount int
	failedAt    time.Time
	// seen is the payments counted, as an over_limit difference keeps them;
	// failedIDs those of them that failed.
	seen, failedIDs []string
}

func (s sentSoFar) total() int64 { return addCapped(s.pending, addCapped(s.paid, s.failed)) }

func addCapped(a, b int64) int64 {
	if b > 0 && a > math.MaxInt64-b {
		return math.MaxInt64
	}
	return a + b
}

// sentSoFar reads the deal's payments in currency, leaving out the send of
// exclude (the check being sent). A payment the shop signed as a test moved
// no money. One whose amount cannot be shown from what is sealed stops the
// payment, as it stops a running total (actionstate#4319).
func (s *dealSession) sentSoFar(ctx context.Context, dealID, currency, exclude string, events []sealedEvent) (sentSoFar, error) {
	var out sentSoFar
	deals, err := s.sealedDeals(ctx)
	if err != nil {
		return out, err
	}
	d := deals[dealID]
	if d == nil || s.shopSaysTest(ctx, dealID) && s.shopOfferAsSealed(ctx, dealID) {
		return out, nil
	}
	if len(d.unshown) > 0 {
		u := d.unshown[0]
		return out, sealedRefusal(&dealapi.AlteredError{RecordID: u.recordID, Kind: dealapi.AlteredKind("act"), DealID: dealID, Missing: u.missing, Total: true})
	}
	for _, p := range d.payments {
		if p.action != "pay" || p.check == exclude || !strings.EqualFold(p.currency, currency) {
			continue
		}
		id := v1EventID(dealID, p.n)
		if i := slices.IndexFunc(events, func(se sealedEvent) bool { return se.CapsuleID == id }); i >= 0 && failedAct(events[i].Event) {
			out.failed = addCapped(out.failed, p.amount)
			out.failedCount, out.failedAt = out.failedCount+1, p.at
			out.seen, out.failedIDs = append(out.seen, id), append(out.failedIDs, id)
			continue
		}
		var leg string
		err := s.db.QueryRowContext(ctx, `SELECT leg_digest FROM deal_v1_sends WHERE deal_id=? AND event_n=?`, dealID, p.n).Scan(&leg)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return out, err
		}
		if leg == "" {
			out.pending = addCapped(out.pending, p.amount)
		} else {
			out.paid = addCapped(out.paid, p.amount)
		}
		out.seen = append(out.seen, sentSeen+id)
	}
	return out, nil
}

// paymentAmount is what this payment may take: its amount or, when higher,
// its authorized maximum; with neither, the order's total. nil when the check
// states none.
func paymentAmount(terms dealTerms, snap dealSnapshot) *int64 {
	amount := snap.AmountMinor
	if m := snap.AuthorizedMaxMinor; m != nil && (amount == nil || *m > *amount) {
		amount = m
	}
	if amount == nil {
		amount, _ = orderTotal(terms.PriceMinor, terms.Quantity)
	}
	return amount
}

// sentOver is a payment that, with what was already sent on its deal, is over
// a per-order limit.
type sentOver struct {
	sent sentSoFar
	// total is what was sent and this payment together.
	total, limit int64
	// mine is that the person set the limit.
	mine     bool
	currency string
}

// perOrderFindings are the rules' findings of a per-order limit, passed or
// failed: the checker compares each payment alone.
func perOrderFindings(r *dealRules) []dealRulesFinding {
	if r == nil || r.Status != "evaluated" {
		return nil
	}
	var out []dealRulesFinding
	for _, f := range r.Findings {
		if limitKind(f.ID) == perOrderKind && f.Check != priceAsOfferedCheck && !isDeclaredRule(f) && !recordedOnly(r, f) {
			out = append(out, f)
		}
	}
	return out
}

// sentOverLimit is the lowest per-order limit, the deal's own or the rules',
// that the pay check's payment passes once what was already sent on the deal
// is added; nil when nothing was sent or none is passed. The order's own total
// is not added to: it is what is being paid off, and the check reads it
// against the limit by itself.
func (s *dealSession) sentOverLimit(ctx context.Context, state dealState, snap dealSnapshot, events []sealedEvent, rules *dealRules, exclude string) (*sentOver, error) {
	if snap.Action != "pay" || dealRole(events) != dealRoleBuyer || len(events) == 0 {
		return nil, nil
	}
	terms := state.terms
	if snap.Terms != nil {
		terms = overlayTerms(terms, *snap.Terms)
	}
	amount := paymentAmount(terms, snap)
	currency := checkCurrency(state, snap)
	// A limit in another currency is not compared by its integer: the check
	// already asks about the changed currency.
	limitCur := cli.FirstNonEmpty(state.intent.Asked.Currency, state.open.Terms.Currency, currency)
	findings := perOrderFindings(rules)
	if amount == nil || !strings.EqualFold(limitCur, currency) || state.intent.MaxTotalMinor == nil && len(findings) == 0 {
		return nil, nil
	}
	sent, err := s.sentSoFar(ctx, events[0].Event.DealID, currency, exclude, events)
	if err != nil || sent.total() == 0 {
		return nil, err
	}
	total := addCapped(sent.total(), *amount)
	var over *sentOver
	consider := func(limit int64, mine bool) {
		if total > limit && (over == nil || limit < over.limit) {
			over = &sentOver{sent: sent, total: total, limit: limit, mine: mine, currency: currency}
		}
	}
	if m := state.intent.MaxTotalMinor; m != nil {
		consider(*m, true)
	}
	for _, f := range findings {
		if limit, ok := signedMinorAmount(f.Limit); ok {
			consider(limit, personSet(f))
		}
	}
	return over, nil
}

// line is the reason said for it, naming what was already sent; limits are
// the ones it names, the per-order one first, and money says an amount.
func (o *sentOver) line(w cli.Wording, limits []limitSaid, money func(int64) string) string {
	v := limitValues(limits)
	v["sent"], v["total"] = money(o.sent.total()), money(o.total)
	s := o.sent
	switch {
	case s.paid == 0 && s.failed == 0:
		return w.Line("card.why.over_limit_sent_pending", v)
	case s.pending == 0 && s.failed == 0:
		return w.Line("card.why.over_limit_sent_paid", v)
	case s.pending == 0 && s.paid == 0:
		return w.Line("card.why.over_limit_sent_failed", v)
	}
	line := w.Line("card.why.over_limit_sent_mixed", v)
	if s.failedCount == 0 {
		return line
	}
	key := "card.why.sent_includes_failed"
	if s.failedCount > 1 {
		key += ".many"
	}
	return line + " " + w.Line(key, cli.V{"amount": money(s.failed), "date": s.failedAt.Format("2 January")})
}

// covered are the failed payments line already speaks of.
func (o *sentOver) covered() []string {
	if o == nil {
		return nil
	}
	return o.sent.failedIDs
}

// difference is the over_limit difference of it, in the place of one the
// payment raised by itself: one reason, naming what was sent.
func (o *sentOver) difference(w cli.Wording, differences []dealDifference) []dealDifference {
	text := o.line(w, []limitSaid{{limitPhrase(spokenMoney(o.limit, o.currency), perOrderKind), o.mine}},
		func(v int64) string { return spokenMoney(v, o.currency) })
	out := slices.DeleteFunc(differences, func(d dealDifference) bool { return d.Rule == "over_limit" })
	return append(out, dealDifference{Question: "asked", Rule: "over_limit", Field: "amount_minor", Text: text, Seen: o.sent.seen})
}

// unasked is whether it counts a payment the check's own over_limit did not.
func (o *sentOver) unasked(check *dealCheckResult) bool {
	if o == nil {
		return false
	}
	var asked []string
	for _, d := range check.Differences {
		if d.Rule == "over_limit" {
			asked = append(asked, d.Seen...)
		}
	}
	return slices.ContainsFunc(o.sent.seen, func(id string) bool {
		return !slices.Contains(asked, id) && !slices.Contains(asked, sentSeen+id)
	})
}
