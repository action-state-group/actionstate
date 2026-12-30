package deal

import (
	"context"
	"encoding/json"
	"slices"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A payment recorded as failed (`deal settle --status failed`) is the agent's
// own word: the money may have left all the same, and paying again is the
// usual way to pay twice. So it counts toward the limits, and any new payment
// to that seller inside the rules' history window asks (actionstate#3587).
//
// failedPaymentCounts is the one switch for the limits: false leaves a failed
// payment out of the rules' history.
const failedPaymentCounts = true

// ruleFailedPaymentBefore is the difference that asks about a payment to a
// seller an earlier payment to whom was recorded as failed.
const ruleFailedPaymentBefore = "failed_payment_before"

// failedAct is a payment of this store recorded as failed: its act, which
// counts no amount (failedActStep), and what its send bound.
func failedAct(ev dealEvent) bool {
	return ev.Act != nil && ev.Act.Action != "commit" && ev.Act.AmountMinor == nil
}

// sentAmount is the amount and currency the send at step n of the deal bound;
// ok is false when the store holds none.
func (s *dealSession) sentAmount(ctx context.Context, dealID string, n int64) (amount int64, currency string, ok bool) {
	err := s.db.QueryRowContext(ctx, `SELECT amount_minor, currency FROM deal_v1_sends WHERE deal_id=? AND event_n=?`, dealID, n).Scan(&amount, &currency)
	return amount, currency, err == nil
}

// sealedFailed is that the holder's sealed book records the payment sent on
// check as failed: an act that counts no amount is not taken at its word.
func (s *dealSession) sealedFailed(ctx context.Context, dealID, check string) bool {
	failed, err := s.sealedFailure(ctx, dealID, check)
	return err == nil && failed
}

// sealedFailure is sealedFailed with the error of a book that cannot be read,
// where whether a failure is recorded is not known.
func (s *dealSession) sealedFailure(ctx context.Context, dealID, check string) (bool, error) {
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil {
		return false, err
	}
	book, err := s.ownBookV1(ctx, d)
	if err != nil {
		return false, err
	}
	failed := false
	var unread error
	for _, r := range book {
		b, ok := settleOf(r)
		if !ok || b.Leg != xdealv1.LegPayer || b.Check == nil || b.Check.Digest != check {
			continue
		}
		member, err := s.ownSettleMember(ctx, d, int(r.Block.Seq))
		var m struct {
			Status string `json:"status"`
		}
		if err == nil {
			err = json.Unmarshal(member, &m)
		}
		// The latest leg of the check says how it went.
		failed, unread = m.Status == legFailed, err
	}
	return failed, unread
}

// sentCheck is the check the payment at step n of the deal was sent on.
func (s *dealSession) sentCheck(ctx context.Context, dealID string, n int64) string {
	var check string
	if err := s.db.QueryRowContext(ctx, `SELECT check_digest FROM deal_v1_sends WHERE deal_id=? AND event_n=?`, dealID, n).Scan(&check); err != nil {
		return ""
	}
	return check
}

// failedSendHistory is the deal's events as the rules history reads the act
// actID, when it is a failed send: with what was sent, or ok false when it is
// left out. Any other act's events are returned unchanged. The copy is read
// only here: the stored event and the sealed records are unchanged, so a store
// written before this reads the same way.
func (s *dealSession) failedSendHistory(ctx context.Context, dealID, actID string, evs []sealedEvent) (_ []sealedEvent, ok bool) {
	for i, se := range evs {
		if se.CapsuleID != actID || !failedAct(se.Event) {
			continue
		}
		amount, currency, found := s.sentAmount(ctx, dealID, se.Event.N)
		if !failedPaymentCounts || !found {
			return nil, false
		}
		act := *se.Event.Act
		act.AmountMinor, act.Currency = &amount, currency
		if act.Action == "pay" {
			act.Direction = "out"
		}
		out := slices.Clone(evs)
		out[i].Event.Act = &act
		return out, true
	}
	return evs, true
}

// failedPay is what a payment that may be recorded as failed bound: from the
// sealed payment where the deal is read from those, as the stored act and send
// are not taken at their word there, and else from them.
func (s *dealSession) failedPay(ctx context.Context, a v1RulesAct, ev dealEvent) (amount int64, currency, check string, ok bool) {
	if p := a.proven; p != nil {
		return p.amount, p.currency, p.check, p.action == "pay"
	}
	if !failedAct(ev) || ev.Act.Action != "pay" {
		return 0, "", "", false
	}
	amount, currency, ok = s.sentAmount(ctx, a.deal, ev.N)
	return amount, currency, s.sentCheck(ctx, a.deal, ev.N), ok
}

// failedPaymentLine is the card's line for the latest payment recorded as
// failed, inside the history window, to the party snap pays, in any of the
// person's stores; "" when there is none.
func (s *dealSession) failedPaymentLine(ctx context.Context, w cli.Wording, state dealState, snap dealSnapshot) (string, error) {
	line, _, err := s.failedPayments(ctx, w, state, snap, nil)
	return line, err
}

// failedPayments is failedPaymentLine with the acts of every such payment.
// The line is not about one of covered, which the card speaks of elsewhere.
func (s *dealSession) failedPayments(ctx context.Context, w cli.Wording, state dealState, snap dealSnapshot, covered []string) (string, []string, error) {
	paying := state.who
	if snap.Who != nil {
		paying = overlayWho(paying, *snap.Who)
	}
	keys := counterpartyKeys(paying, state.open.Channel)
	stores, _, err := s.readableStores(ctx)
	if err != nil {
		return "", nil, err
	}
	since := cli.Clock().Add(-cli.RulesHistoryDays * 24 * time.Hour)
	var latest time.Time
	line := ""
	var seen []string
	for _, store := range stores {
		acts, _, err := store.v1RulesActs(ctx)
		if err != nil {
			return "", nil, err
		}
		for _, a := range acts {
			if a.at.Before(since) {
				continue
			}
			evs, err := store.v1Events(ctx, a.deal)
			if err != nil {
				continue
			}
			i := slices.IndexFunc(evs, func(se sealedEvent) bool { return se.CapsuleID == a.id })
			if i < 0 || evs[i].Event.Act == nil {
				continue
			}
			amount, currency, check, ok := store.failedPay(ctx, a, evs[i].Event)
			then, err := foldDeal(evs[:i])
			if !ok || err != nil || !store.sealedFailed(ctx, a.deal, check) {
				continue
			}
			paid := then.who
			if sn, ok := actSnapshot(evs, evs[i].Event.Act.AuthorizedBy); ok && sn.Event.Snapshot != nil && sn.Event.Snapshot.Who != nil {
				paid = overlayWho(paid, *sn.Event.Snapshot.Who)
			}
			paidKeys := counterpartyKeys(paid, then.open.Channel)
			same := sameParty(keys, paidKeys)
			if len(keys) == 0 && len(paidKeys) == 0 {
				same = sameName(paying, paid)
			}
			if !same {
				continue
			}
			seen = append(seen, a.id)
			if slices.Contains(covered, a.id) || line != "" && !a.at.After(latest) {
				continue
			}
			latest = a.at
			line = w.Line("card.why.failed_before", cli.V{"amount": spokenMoney(amount, currency), "date": a.at.Format("2 January")})
		}
	}
	return line, seen, nil
}
