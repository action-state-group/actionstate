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
	for i, se := range events {
		a := se.Event.Act
		if se.Event.Kind != "act" || a == nil || a.Action != "pay" || a.AmountMinor == nil {
			continue
		}
		var checked *dealSnapshot
		if sn, ok := actSnapshot(events, a.AuthorizedBy); ok {
			checked = sn.Event.Snapshot
		}
		// Who the deal was with when it was sent: the seller may have been
		// switched since.
		then, err := foldDeal(events[:i])
		if err != nil {
			then = state
		}
		paid := who(then.who, checked)
		paidKeys := counterpartyKeys(paid, state.open.Channel)
		same := sameParty(keys, paidKeys)
		if len(keys) == 0 && len(paidKeys) == 0 {
			// A name alone names the seller; the account is not who they are.
			same = sameName(paying, paid)
		}
		if !same {
			continue
		}
		// The party alone: a changed account is not a first dealing.
		toThem = true
		samePayee := paid.Payee == paying.Payee || sameID("payee", paid.Payee, paying.Payee)
		if samePayee && snap.AmountMinor != nil && *a.AmountMinor == *snap.AmountMinor && strings.EqualFold(cli.FirstNonEmpty(a.Currency, state.open.Terms.Currency), currency) {
			sameAmountAt = se.Event.At
		}
	}
	return toThem, sameAmountAt
}

// actedInThisDeal is whether this deal holds an act the engine's same-amount
// finding may be about, matched as the engine matches: the amount, currency
// and action class, and the payee its step named (the engine's target).
func actedInThisDeal(state dealState, snap dealSnapshot, currency string, events []sealedEvent) bool {
	payee := func(sn *dealSnapshot) string {
		if sn == nil || sn.Who == nil {
			return ""
		}
		return sn.Who.Payee
	}
	to := payee(&snap)
	if snap.AmountMinor == nil || to == "" {
		return false
	}
	class := dealActionClass(state.open.Type, snap.Action, "")
	// The rules read the opening currency where the step states none, the card
	// the deal's current one: either counts.
	in := func(c string) bool {
		c = cli.FirstNonEmpty(c, state.open.Terms.Currency)
		return strings.EqualFold(c, currency) || strings.EqualFold(c, state.open.Terms.Currency)
	}
	return slices.ContainsFunc(events, func(se sealedEvent) bool {
		a := se.Event.Act
		if se.Event.Kind != "act" || a == nil || a.AmountMinor == nil || *a.AmountMinor != *snap.AmountMinor ||
			dealActionClass(state.open.Type, a.Action, "") != class || !in(a.Currency) {
			return false
		}
		sent, ok := actSnapshot(events, a.AuthorizedBy)
		if !ok {
			return false
		}
		was := payee(sent.Event.Snapshot)
		return was == to || was != "" && sameID("payee", was, to)
	})
}

// sameName compares two parties that carry no identity key: by name, or by
// the account when neither is named.
func sameName(a, b dealWho) bool {
	if strings.TrimSpace(a.Name) == "" && strings.TrimSpace(b.Name) == "" {
		return a.Payee != "" && sameID("payee", a.Payee, b.Payee)
	}
	return sameID("name", a.Name, b.Name)
}

// firstReason puts line, when why holds it, ahead of every other reason.
func firstReason(why []string, line string) []string {
	if line == "" || !slices.Contains(why, line) {
		return why
	}
	return append([]string{line}, slices.DeleteFunc(slices.Clone(why), func(s string) bool { return s == line })...)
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
