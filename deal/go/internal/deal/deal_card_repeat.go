package deal

import (
	"regexp"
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

var (
	ibanShape   = regexp.MustCompile(`^[A-Z]{2}[0-9]{2}[A-Z0-9]{11,30}$`)
	digitsShape = regexp.MustCompile(`^[0-9]([0-9 ./-]*)[0-9]$`)
	// A North American phone number, which is none.
	phoneShape = regexp.MustCompile(`^(1[ .-])?[0-9]{3}[ .-][0-9]{3}[ .-][0-9]{4}$`)
)

// accountPayee is whether a payee is a bank account number: an IBAN whose
// check digits hold, or 8 to 17 digits, however they are grouped. A name, a
// phone number (with +, or grouped as one), and a node id are none.
func accountPayee(v string) bool {
	v = strings.TrimSpace(v)
	n := strings.ToUpper(accountSeparators.Replace(v))
	if digitsShape.MatchString(v) && !phoneShape.MatchString(v) {
		return len(n) >= 8 && len(n) <= 17
	}
	if !ibanShape.MatchString(n) {
		return false
	}
	rem := 0
	for _, c := range n[4:] + n[:4] {
		if c >= 'A' {
			rem = (rem*100 + int(c-'A') + 10) % 97
		} else {
			rem = (rem*10 + int(c-'0')) % 97
		}
	}
	return rem == 1
}

// accountMask says each payee of the deal that is a bank account number by its
// last four, wherever a line quotes it (actionstate#4022). No record changes.
func accountMask(w cli.Wording, state dealState, snap dealSnapshot, events []sealedEvent) *strings.Replacer {
	var numbers []string
	seen := map[string]bool{}
	add := func(who dealWho) {
		for _, v := range []string{who.Payee, who.Name} {
			if v = strings.TrimSpace(v); !seen[v] && accountPayee(v) {
				seen[v] = true
				numbers = append(numbers, v)
			}
		}
	}
	for _, who := range []dealWho{state.who, state.open.Who, state.legFirst} {
		add(who)
	}
	if snap.Who != nil {
		add(*snap.Who)
	}
	for _, se := range events {
		if sn := se.Event.Snapshot; sn != nil && sn.Who != nil {
			add(*sn.Who)
		}
	}
	// The longest first: a number inside another is not said for it.
	slices.SortStableFunc(numbers, func(a, b string) int { return len(b) - len(a) })
	var pairs []string
	for _, v := range numbers {
		pairs = append(pairs, v, w.Line("card.account.ending", cli.V{"ending": lastFour(strings.ToUpper(accountSeparators.Replace(v)))}))
	}
	return strings.NewReplacer(pairs...)
}

func maskAccountAsk(m *strings.Replacer, ask cli.Ask) cli.Ask {
	for _, s := range []*string{&ask.Question, &ask.Facts, &ask.Terms, &ask.GoodToKnow, &ask.Next, &ask.Reply, &ask.HoldSay} {
		*s = m.Replace(*s)
	}
	why := slices.Clone(ask.Why)
	for i := range why {
		why[i] = m.Replace(why[i])
	}
	ask.Why = why
	return ask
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
