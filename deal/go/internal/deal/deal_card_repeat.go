package deal

import (
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// paidInThisDeal reads this deal's own records for the party snap pays:
// whether a payment to them went out (sent or settled; a failed one counts no
// amount), and when the last one of this amount and currency did ("" none).
// Unlike Recipient.FirstTime, which counts only other deals.
func paidInThisDeal(state dealState, snap dealSnapshot, currency string, events []sealedEvent) (toThem bool, sameAmountAt string) {
	who := func(base dealWho, sn *dealSnapshot) dealWho {
		if sn != nil && sn.Who != nil {
			return overlayWho(base, *sn.Who)
		}
		return base
	}
	paying := who(state.who, &snap)
	keys := counterpartyKeys(paying, state.open.Channel)
	for _, se := range events {
		a := se.Event.Act
		if se.Event.Kind != "act" || a == nil || a.Action != "pay" || a.AmountMinor == nil {
			continue
		}
		var checked *dealSnapshot
		if sn, ok := actSnapshot(events, a.AuthorizedBy); ok {
			checked = sn.Event.Snapshot
		}
		paid := who(state.open.Who, checked)
		paidKeys := counterpartyKeys(paid, state.open.Channel)
		same := sameParty(keys, paidKeys)
		if len(keys) == 0 && len(paidKeys) == 0 {
			same = payeeOf(paying) != "" && payeeOf(paying) == payeeOf(paid)
		}
		if !same {
			continue
		}
		// The party alone: a changed account is not a first dealing.
		toThem = true
		if paid.Payee == paying.Payee && snap.AmountMinor != nil && *a.AmountMinor == *snap.AmountMinor && strings.EqualFold(a.Currency, currency) {
			sameAmountAt = se.Event.At
		}
	}
	return toThem, sameAmountAt
}

// repeatsSameAmount is whether a dedupe finding failed on an act of the same
// amount to the same payee, in capsule-engine's words for that. It does not
// say in which deal the act was: paidInThisDeal does.
func repeatsSameAmount(r dealCheckResult) bool {
	return r.Rules != nil && slices.ContainsFunc(r.Rules.Findings, func(f dealRulesFinding) bool {
		return strings.HasPrefix(f.Check, "dedupe/") && f.Verdict == "fail" && strings.Contains(f.Reason, "same amount to the same payee")
	})
}

// repeatHereLine says this deal already sent this amount, and how long ago
// when the record's time says.
func repeatHereLine(w cli.Wording, amount, at string) string {
	key, v := "card.why.repeat_here", cli.V{"amount": amount}
	if t, err := time.Parse(time.RFC3339Nano, at); err == nil && !cli.Clock().Before(t) {
		ago, n := cli.Clock().Sub(t), 0
		switch {
		case ago < time.Minute:
			key += ".now"
		case ago < time.Hour:
			key, n = key+".minute", int(ago/time.Minute)
		case ago < 48*time.Hour:
			key, n = key+".hour", int(ago/time.Hour)
		default:
			key, n = key+".day", int(ago/(24*time.Hour))
		}
		if n > 1 {
			key += "s"
		}
		v["n"] = strconv.Itoa(n)
	}
	return w.Line(key, v)
}
