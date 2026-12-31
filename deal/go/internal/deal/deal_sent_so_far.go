// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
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

// perOrderLimit is one limit on each order: the deal's own, or a rules
// finding's. alone is that the payment by itself is over it, which the check
// and the rules say without this file.
type perOrderLimit struct {
	minor              int64
	mine, rules, alone bool
}

// sentOver is a pay check over a per-order limit: with what was already sent
// on its deal, or by the order's own total.
type sentOver struct {
	sent sentSoFar
	// total is what was sent and this payment together; order is the order's
	// own total, 0 when the terms state none.
	total, order, limit int64
	// mine is that the person set the limit.
	mine bool
	// raise is that the check has to say it: nothing else does.
	raise bool
	// rulesSay is that the binding limit is the rules' and the payment alone
	// is over it.
	rulesSay bool
	currency string
}

// pickPerOrder is the one choice of limit, owner and total, for the check and
// for the send. The limit is compared with the larger of the order's total
// and what was sent plus this payment (never their sum, which would count a
// deposit twice). The lowest one passed binds, the person's at a tie (limits
// lists it first); nil when none is passed.
func pickPerOrder(limits []perOrderLimit, sent sentSoFar, payment, order int64) *sentOver {
	o := sentOver{sent: sent, total: addCapped(sent.total(), payment), order: order}
	var binding *perOrderLimit
	for i, l := range limits {
		if o.onOrder() <= l.minor {
			continue
		}
		if binding == nil || l.minor < binding.minor {
			binding = &limits[i]
		}
		// A rules limit the order passes and the payment does not: the rules
		// compare only the payment.
		o.raise = o.raise || l.rules && !l.alone && order > l.minor
	}
	if binding == nil {
		return nil
	}
	o.limit, o.mine = binding.minor, binding.mine
	o.rulesSay = binding.rules && binding.alone
	o.raise = o.raise || o.together()
	return &o
}

// together is whether the payments are over the limit, not only the order.
func (o *sentOver) together() bool { return o.sent.total() > 0 && o.total > o.limit }

// onOrder is what the limit was compared with.
func (o *sentOver) onOrder() int64 { return max(o.order, o.total) }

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

// perOrderOver reads what pickPerOrder chooses from: own, the deal's own
// limit as of the moment asked about, the rules' findings, what was sent on
// the deal and the pay check itself.
//
// The rules' checker compares each payment alone, and says who set a limit
// only when it fails one. So ask, run over the step with the larger figure as
// its amount, is what says whose a limit is; nil when that is not said.
func (s *dealSession) perOrderOver(ctx context.Context, own *int64, state dealState, snap dealSnapshot, events []sealedEvent, rules *dealRules, exclude string, ask func(int64) ([]dealRulesFinding, error)) (*sentOver, error) {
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
	if amount == nil || !strings.EqualFold(limitCur, currency) || own == nil && len(findings) == 0 {
		return nil, nil
	}
	sent, err := s.sentSoFar(ctx, events[0].Event.DealID, currency, exclude, events)
	if err != nil {
		return nil, err
	}
	var order int64
	if t, _ := orderTotal(terms.PriceMinor, terms.Quantity); t != nil {
		order = *t
	}
	var limits []perOrderLimit
	if own != nil {
		limits = append(limits, perOrderLimit{minor: *own, mine: true})
	}
	onOrder := max(order, addCapped(sent.total(), *amount))
	var probed []dealRulesFinding
	for _, f := range findings {
		limit, ok := signedMinorAmount(f.Limit)
		if !ok || onOrder <= limit {
			continue
		}
		alone := f.Verdict == "fail"
		if !alone && ask != nil {
			if probed == nil {
				if probed, err = ask(onOrder); err != nil {
					return nil, err
				}
			}
			i := slices.IndexFunc(probed, func(p dealRulesFinding) bool { return p.ID == f.ID && p.Verdict == "fail" })
			if i < 0 {
				continue
			}
			f = probed[i]
		}
		limits = append(limits, perOrderLimit{minor: limit, mine: personSet(f), rules: true, alone: alone})
	}
	o := pickPerOrder(limits, sent, *amount, order)
	if o != nil {
		o.currency = currency
	}
	return o, nil
}

// askOfAmount is the ask of perOrderOver: the pinned checker's findings on
// the step snapshot, read as one payment of the amount given.
func (s *dealSession) askOfAmount(ctx context.Context, snapshot string, events []sealedEvent) func(int64) ([]dealRulesFinding, error) {
	return func(amount int64) ([]dealRulesFinding, error) {
		asked := slices.Clone(events)
		i := slices.IndexFunc(asked, func(se sealedEvent) bool { return se.CapsuleID == snapshot && se.Event.Snapshot != nil })
		if i < 0 {
			return nil, fmt.Errorf("%w: the checked step %s is not held", cli.ErrConflict, snapshot)
		}
		sn := *asked[i].Event.Snapshot
		sn.AmountMinor = &amount
		if sn.AuthorizedMaxMinor != nil {
			sn.AuthorizedMaxMinor = &amount
		}
		asked[i].Event.Snapshot = &sn
		input, history, err := s.rulesInput(ctx, snapshot, asked)
		if err != nil {
			return nil, err
		}
		rules := runRulesChecker(ctx, s.p, dealRole(events), input, history, false)
		if rules.Status != "evaluated" {
			return nil, cli.InputError("your rules checker could not answer (" + rules.Reason + "), so the deal's payments together could not be held to your limit. Nothing was sent")
		}
		return perOrderFindings(&rules), nil
	}
}

// line is the reason said for it, naming what was already sent; limits are
// the ones it names, the per-order one first, and money says an amount.
func (o *sentOver) line(w cli.Wording, limits []limitSaid, money func(int64) string) string {
	v := limitValues(limits)
	// The order alone is over: nothing sent is what takes it there.
	if !o.together() {
		if o.order <= o.limit {
			return w.Line("card.why.over_limit", v)
		}
		v["order"] = money(o.order)
		return w.Line("card.why.over_limit_order", v)
	}
	v["sent"], v["total"] = money(o.sent.total()), money(o.total)
	s := o.sent
	switch {
	case s.paid == 0 && s.failed == 0:
		return w.Line("card.why.over_limit_sent_pending", v)
	case s.pending == 0 && s.failed == 0:
		return w.Line("card.why.over_limit_sent_paid", v)
	case s.pending == 0 && s.paid == 0 && s.failedCount == 1:
		return w.Line("card.why.over_limit_sent_failed", v)
	case s.pending == 0 && s.paid == 0:
		v["n"] = strconv.Itoa(s.failedCount)
		return w.Line("card.why.over_limit_sent_failed.many", v)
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

// covered are the failed payments line already speaks of: none when only the
// order is over, as the line then names no payment.
func (o *sentOver) covered() []string {
	if o == nil || !o.together() {
		return nil
	}
	return o.sent.failedIDs
}

// difference is the over_limit difference of it, in the place of one the
// payment raised by itself: one reason, naming what was sent.
func (o *sentOver) difference(w cli.Wording, differences []dealDifference) []dealDifference {
	text := o.line(w, []limitSaid{{limitPhrase(spokenMoney(o.limit, o.currency), perOrderKind), o.mine}},
		func(v int64) string { return spokenMoney(v, o.currency) })
	var seen []string
	if o.together() {
		seen = o.sent.seen
	}
	out := slices.DeleteFunc(differences, func(d dealDifference) bool { return d.Rule == "over_limit" })
	return append(out, dealDifference{Question: "asked", Rule: "over_limit", Field: "amount_minor", Text: text, Seen: seen})
}

// unasked is whether the payments together count one the check's own
// over_limit did not.
func (o *sentOver) unasked(check *dealCheckResult) bool {
	if o == nil || !o.together() {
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
