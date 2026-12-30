package deal

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// The rules compare the payee, so "I can't find a payment to this seller" is
// untrue beside a payment to the same name or domain under another payee
// (actionstate#4030).

// sayPaidToAnotherPayee takes the no-payment-found line, where this person's
// records hold a payment to the same name or domain under another payee: it
// goes where the card already says what the payee or address was and is now,
// else it says the seller was paid under a different payee. It changes words
// only: the check still asks.
func (s *dealSession) sayPaidToAnotherPayee(ctx context.Context, w cli.Wording, state dealState, snap dealSnapshot, why []string) ([]string, error) {
	// "First time dealing" says the same untruth where the seller is known by
	// name or website alone.
	v := cli.V{"days": strconv.Itoa(cli.RulesHistoryDays)}
	i := slices.IndexFunc(why, func(l string) bool {
		return l == w.Line("card.why.first_payment", v) || l == w.Line("card.why.first_dealing", v)
	})
	if i < 0 {
		return why, nil
	}
	paid, err := s.paidUnderAnotherPayee(ctx, state, snap)
	if err != nil || !paid {
		return why, err
	}
	if slices.ContainsFunc(why, func(l string) bool {
		return startsAs(l, w, "card.why.payee_was") || startsAs(l, w, "card.why.receiving_address_changed")
	}) {
		return slices.Delete(slices.Clone(why), i, i+1), nil
	}
	out := slices.Clone(why)
	out[i] = w.Line("card.why.paid_other_payee", nil)
	return out, nil
}

// startsAs is whether line reads as the wording key's line: its words in
// order, whatever its values are.
func startsAs(line string, w cli.Wording, key string) bool {
	const mark = "\x00"
	parts := strings.Split(w.Line(key, cli.V{"old": mark, "new": mark, "shop": mark, "was": mark, "now": mark}), mark)
	rest, ok := strings.CutPrefix(line, parts[0])
	for _, part := range parts[1:] {
		if !ok {
			return false
		}
		_, rest, ok = strings.Cut(rest, part)
	}
	return ok
}

// paidUnderAnotherPayee is whether any of the person's stores holds a payment,
// inside the rules' history window, to the name or domain snap pays under
// another payee.
func (s *dealSession) paidUnderAnotherPayee(ctx context.Context, state dealState, snap dealSnapshot) (bool, error) {
	paying := state.who
	if snap.Who != nil {
		paying = overlayWho(paying, *snap.Who)
	}
	if paying.Payee == "" {
		return false, nil
	}
	stores, _, err := s.readableStores(ctx)
	if err != nil {
		return false, err
	}
	since := cli.Clock().Add(-cli.RulesHistoryDays * 24 * time.Hour)
	for _, store := range stores {
		acts, _, err := store.v1RulesActs(ctx)
		if err != nil {
			return false, err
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
			if i < 0 {
				continue
			}
			// A failed payment's act holds no amount: it is no payment made.
			act := evs[i].Event.Act
			if act == nil || act.Action != "pay" || act.AmountMinor == nil {
				continue
			}
			then, err := foldDeal(evs[:i])
			if err != nil {
				continue
			}
			paid := then.who
			if sn, ok := actSnapshot(evs, act.AuthorizedBy); ok && sn.Event.Snapshot != nil && sn.Event.Snapshot.Who != nil {
				paid = overlayWho(paid, *sn.Event.Snapshot.Who)
			}
			sameSeller := paid.Name != "" && paying.Name != "" && sameID("name", paid.Name, paying.Name) ||
				paid.Domain != "" && paying.Domain != "" && sameSite(paid.Domain, paying.Domain)
			// On a marketplace many sellers share the site and may share a
			// name: only an identity of their own says it is the same one.
			if onMarketplace(paying, state.open.Channel) || onMarketplace(paid, then.open.Channel) {
				sameSeller = sharesKey(counterpartyKeys(paid, "marketplace"), counterpartyKeys(paying, "marketplace"))
			}
			if sameSeller && paid.Payee != "" && !sameID("payee", paid.Payee, paying.Payee) {
				return true, nil
			}
		}
	}
	return false, nil
}

// onMarketplace is whether w is a party of a marketplace: the deal's channel,
// or a site many independent sellers share.
func onMarketplace(w dealWho, channel string) bool {
	return channel == "marketplace" || w.Domain != "" && len(counterpartyKeys(dealWho{Domain: w.Domain}, "")) == 0
}
