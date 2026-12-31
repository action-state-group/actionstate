package deal

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/deal/go/dealprofile"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// A payment is held to what was agreed, not only to the person's limit:
// what it takes now, with what was already sent,
// is compared with the agreed total.

// charge is what a payment check takes: the expected charge, the most it may
// take, the currency and who it goes to.
type charge struct {
	amount, max int64
	currency    string
	seller      string
}

func chargeOf(n dealSnapshot, agreedCurrency string) charge {
	if n.Action != "pay" || n.AmountMinor == nil {
		return charge{}
	}
	c := charge{amount: *n.AmountMinor, max: *n.AmountMinor, currency: agreedCurrency}
	if m := n.AuthorizedMaxMinor; m != nil && *m > c.max {
		c.max = *m
	}
	if n.Terms != nil && n.Terms.Currency != "" {
		c.currency = strings.ToUpper(n.Terms.Currency)
	}
	c.seller = sellerKey(n.Who)
	return c
}

// countSent sets what the deal's steps say about money already out: what was
// sent and has not failed, less what came back, when the latest went, the
// currencies that cannot be added, and the charge the person last said yes to
// with nothing sent since.
func (s *dealState) countSent(events []sealedEvent) {
	agreed := strings.ToUpper(s.agreed.Currency)
	counted := map[string]bool{}
	// moved counts the steps that changed what is out: a yes holds for the
	// payments as they stood at its check.
	type asked struct {
		charge
		moved int
	}
	var yes charge
	var moved int
	checks := map[string]asked{}
	var checked charge
	for _, se := range events {
		switch e := se.Event; {
		case e.Snapshot != nil:
			checked = chargeOf(*e.Snapshot, agreed)
		case e.Check != nil:
			checks[se.CapsuleID] = asked{checked, moved}
		case e.Approval != nil:
			// A no takes the yes back. A pass recorded with no question put
			// to the person is not an answer of theirs, either way.
			// Only an answer to a payment check bears on a payment, and a yes
			// that was not applied (repeated, or to a card since replaced) leaves
			// what was answered before.
			a := e.Approval
			if a.Approver == "standing_intent" || checks[a.Check].charge == (charge{}) || a.Proceed && a.Reason != "" {
				continue
			}
			yes = charge{}
			if c := checks[a.Check]; a.Proceed && c.moved == moved {
				yes = c.charge
			}
		case e.Act == nil:
		case e.Act.Action == "pay" && e.Act.Direction != "in":
			// A send spends the yes, one that then failed included.
			yes, moved = charge{}, moved+1
			if e.Act.AmountMinor == nil {
				continue
			}
			if cur := strings.ToUpper(e.Act.Currency); cur != "" && agreed != "" && cur != agreed {
				s.paidOther = cur
				continue
			}
			counted[se.CapsuleID] = true
			s.paid += *e.Act.AmountMinor
			s.paidAt = e.At
		case e.Act.AmountMinor != nil && e.Act.Direction == "in" && counted[e.Act.Reverses]:
			yes, moved = charge{}, moved+1
			s.paid = max(s.paid-*e.Act.AmountMinor, 0)
		}
	}
	s.saidYesTo, s.paidMoves = yes, moved
}

// sellerKey is who a payment goes to: every identifier, each read as its kind
// is, so two sellers of one name and site differ by the rest. The domain's age
// identifies nobody.
func sellerKey(w *dealWho) string {
	if w == nil {
		return ""
	}
	var parts []string
	for _, id := range [][2]string{{"name", w.Name}, {"domain", w.Domain}, {"phone", w.Phone}, {"email", w.Email}, {"payee", w.Payee}, {"relay_address", w.RelayAddress}, {"profile_id", w.ProfileID}} {
		v, err := dealprofile.Normalize(id[0], id[1])
		if err != nil {
			v = strings.TrimSpace(id[1])
		}
		parts = append(parts, v)
	}
	return strings.Join(parts, "\x00")
}

// agreedToPay is the total the agreed offer has the payer pay: the price
// times the quantity, or what the buyer's rows owe where that is more (tax,
// shipping) or where no price is stated. It is read from the offer, never from
// terms a later yes changed. nil when the offer states none, or the payment
// goes to another shop than the offer's.
func (s dealState) agreedToPay() *int64 {
	a := s.open.agreedTotal
	if a == nil || s.open.agreedUnstated || !sameShop(s.legFirst, s.open.Who) {
		return nil
	}
	total := a.total
	if product, ok := orderTotal(a.terms.PriceMinor, a.terms.Quantity); ok && product != nil && *product > total {
		total = *product
	}
	return &total
}

// What a payment card says when a figure could not be compared.
const (
	notComparedNote = "The amount could not be compared: no agreed total in this currency is recorded"
	otherPaidPrefix = "An earlier payment in "
	otherPaidSuffix = " is not added: it cannot be compared"
)

// comparisonNotes are the notes of a check that the card shows with its facts.
func comparisonNotes(r dealCheckResult) (out []string) {
	for _, n := range r.Notes {
		if n == notComparedNote || strings.HasPrefix(n, otherPaidPrefix) {
			out = append(out, n)
		}
	}
	return out
}

// overAgreed adds the difference of a payment that takes more than was agreed:
// its amount, or its authorized maximum where larger. It is a rule of an
// agreed x-deal-v1 offer only.
func overAgreed(s dealState, snap dealSnapshot, proposed dealTerms, r *dealCheckResult) {
	if snap.Action != "pay" || snap.AmountMinor == nil || s.open.agreedTotal == nil {
		return
	}
	takes, field := *snap.AmountMinor, "amount_minor"
	if m := snap.AuthorizedMaxMinor; m != nil && *m > takes {
		takes, field = *m, "authorized_max_minor"
	}
	if s.paidOther != "" {
		r.Notes = append(r.Notes, otherPaidPrefix+s.paidOther+otherPaidSuffix)
	}
	currency := cli.FirstNonEmpty(proposed.Currency, s.agreed.Currency)
	agreed := s.agreedToPay()
	if agreed == nil || !sameCurrency(s.open.agreedTotal.terms.Currency, currency) {
		r.Notes = append(r.Notes, notComparedNote)
		return
	}
	// Never past the type: what is left to pay is compared with this payment.
	left := *agreed - s.paid
	now := chargeOf(snap, strings.ToUpper(s.agreed.Currency))
	now.currency = strings.ToUpper(currency)
	// A company order paid by invoice asks each time, a yes to the same
	// total on record included.
	invoiced := s.business && snap.Recourse != nil && normRail(snap.Recourse.Rail) == "invoice"
	if takes <= left || s.saidYesTo == now && !invoiced {
		return
	}
	cur := proposed.Currency
	amount := func(v int64) string { return spokenMoney(v, cur) }
	// A maximum over the expected charge is what may be taken, not what is.
	upTo := ""
	if field == "authorized_max_minor" {
		upTo = "up to "
	}
	text := fmt.Sprintf("More than was agreed: agreed %s, this payment %s%s, %s over", amount(*agreed), upTo, amount(takes), amount(takes-left))
	if s.paid > 0 {
		when := s.paidAt
		if at, err := time.Parse(time.RFC3339, when); err == nil {
			when = at.UTC().Format("2 Jan 2006 15:04 UTC")
		}
		text = fmt.Sprintf("More than was agreed: agreed %s, already sent %s (last on %s), this payment %s%s, %s over", amount(*agreed), amount(s.paid), when, upTo, amount(takes), amount(takes-left))
	}
	if listed := listedAs(snap); listed != "" && s.paid == 0 && field == "amount_minor" && addsUp(*agreed, takes, snap) {
		text = fmt.Sprintf("The total is %s: the agreed %s, plus %s the shop lists as %s", amount(takes), amount(*agreed), amount(takes-*agreed), listed)
	}
	r.Differences = append(r.Differences, dealDifference{Question: "terms", Rule: "terms_changed", Field: field, Text: text})
}

// movedPastCheck is whether money sent or returned since the pay check named
// check leaves its payment one the send would refuse: it asked about an amount
// over what was agreed, or what was sent since now takes it over. state is the
// deal folded with its agreed total.
func movedPastCheck(state dealState, events []sealedEvent, check string) bool {
	var snap *dealSnapshot
	for i, se := range events {
		switch e := se.Event; {
		case e.Snapshot != nil:
			snap = e.Snapshot
		case se.CapsuleID == check && e.Check != nil:
			if snap == nil || snap.Action != "pay" {
				return false
			}
			then, now := state, state
			then.countSent(events[:i+1])
			now.countSent(events)
			if then.paidMoves == now.paidMoves {
				return false
			}
			now.saidYesTo = charge{}
			var proposed dealTerms
			if snap.Terms != nil {
				proposed = *snap.Terms
			}
			var r dealCheckResult
			overAgreed(now, *snap, proposed, &r)
			return overAgreedLine(*e.Check) != "" || len(r.Differences) > 0
		}
	}
	return false
}

// overAgreedLine is the card's line for the difference overAgreed adds, ""
// when there is none.
func overAgreedLine(r dealCheckResult) string {
	for _, d := range r.Differences {
		if d.Rule == "terms_changed" && (d.Field == "amount_minor" || d.Field == "authorized_max_minor") {
			return d.Text + "."
		}
	}
	return ""
}

// listedAs names the lines the checkout lists beside the price, "" for none.
func listedAs(snap dealSnapshot) string {
	var names []string
	for name, v := range map[string]*int64{"tax": snap.TaxMinor, "shipping": snap.ShippingMinor} {
		if v != nil && *v > 0 {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	slices.Reverse(names)
	return strings.Join(names, " and ")
}

// addsUp is whether the agreed total and the listed lines make the whole
// amount. The lines are typed by the agent: they word the question and never
// pass it.
func addsUp(agreed, takes int64, snap dealSnapshot) bool {
	sum := agreed
	for _, v := range []*int64{snap.TaxMinor, snap.ShippingMinor} {
		if v == nil {
			continue
		}
		if *v < 0 || *v > takes {
			return false
		}
		sum += *v
	}
	return sum == takes
}

// checkoutLines are on a pay the lines the checkout lists beside the price.
type checkoutLines struct {
	// TaxMinor and ShippingMinor are, on a pay, the lines the checkout lists
	// beside the price; they are part of amount_minor.
	TaxMinor      *int64 `json:"tax_minor,omitempty"`
	ShippingMinor *int64 `json:"shipping_minor,omitempty"`
}
