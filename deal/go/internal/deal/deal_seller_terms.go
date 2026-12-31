package deal

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/action-state-group/actionstate/deal/go/dealcheck"
	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// The terms a seller sets (actionstate#4506): how to pay and to which account,
// the refund and return terms, and the mark of a test payment. One the user
// never named is not the agent's pick. What an agent does choose between a
// shop's offers (a delivery, a rate) is no member here and stays its pick.
var sellerSetConditions = map[string]bool{
	"payment_term":        true,
	bankAccountCondition:  true,
	refundTermsCondition:  true,
	refundPolicyCondition: true,
	"refund_policy":       true,
	"return_terms":        true,
	"return_policy":       true,
	"return_days":         true,
	"return_window":       true,
	"test_payment":        true,
}

// sellerSet reports whether field is a condition the seller sets, and its name
// among the conditions.
func sellerSet(field string) (string, bool) {
	name, ok := strings.CutPrefix(field, "conditions.")
	return name, ok && sellerSetConditions[name]
}

// unpickSellerTerms moves the seller's own terms from the agent's picks to the
// ones said as nobody's pick, so neither the check's note nor the report says
// the agent picked them.
func unpickSellerTerms(picked, unattributed []dealcheck.MaterialityAttribute) (agents, unknown []dealcheck.MaterialityAttribute) {
	agents, unknown = []dealcheck.MaterialityAttribute{}, unattributed
	for _, a := range picked {
		if _, ok := sellerSet(a.Field); ok {
			unknown = append(unknown, a)
		} else {
			agents = append(agents, a)
		}
	}
	return agents, unknown
}

// orderWithinLimit is whether snap is a buyer's order of a purchase, paid later
// by rail, whose total the person's noted limit covers.
func (s dealState) orderWithinLimit(snap dealSnapshot, proposed dealTerms, rail string) bool {
	limit := s.intent.MaxTotalMinor
	if snap.Action != "commit" || s.open.Type != "purchase" || s.open.Intent.PartyRole == dealRoleSeller || limit == nil || !paidLater(proposed, rail) {
		return false
	}
	total, _ := limitBound(proposed, snap)
	return total != nil && *total <= *limit
}

// orderTermLines are the terms the seller sets that a passing order went
// through with, said in words of their source, or of none (actionstate#4532).
func orderTermLines(w cli.Wording, state dealState, snap dealSnapshot, events []sealedEvent, r dealCheckResult) []string {
	if !r.orderFits {
		return nil
	}
	_, terms, _ := state.proposal(&snap)
	lines, _ := cardSellerTerms(w, state, terms, events, &r)
	for i := range lines {
		lines[i] += "."
	}
	if state.shopSaysTest {
		lines = append(lines, capitalized(w.Line("card.facts.test_payment", nil))+".")
	}
	links := slices.DeleteFunc(slices.Clone(r.Picked), func(a dealcheck.MaterialityAttribute) bool { return a.Field != fieldRefundPolicy })
	notes := pickNoteList(w, r, links, shopDomain(state, snap), false)
	if len(notes) == 0 && len(links) > 0 {
		// No link the card can show: the words as they are.
		notes = []string{w.Line("card.pick.order_terms", cli.V{"terms": sellerTermPhrase(links[0])}) + "."}
	}
	return append(lines, notes...)
}

// sellerTerms are the conditions of the offer a buyer's deal rests on where the
// seller signed it, their account fingerprinted as the check's own is; nil
// where the offer is the holder's own or is not held.
func (s *dealSession) sellerTerms(ctx context.Context, dealID string, events []sealedEvent) (map[string]string, error) {
	if !s.v1 {
		return nil, nil
	}
	d, offer := s.agreedOfferOf(ctx, dealID)
	if offer == nil || d.Role != xdealv1.RoleBuyer {
		return nil, nil
	}
	held, err := s.offerByDigest(ctx, d.OfferDigest)
	if err != nil || held == nil || held.Own {
		return nil, err
	}
	terms := dealTerms{Conditions: maps.Clone(offer.Terms.Conditions)}
	if err := s.fingerprintAccount(ctx, dealID, events, &terms); err != nil {
		return nil, err
	}
	return terms.Conditions, nil
}

// cardSellerTerms takes out of r, a card's copy of the check, the picks the
// card says in words of their source, and returns those words: the seller's
// terms where the offer it signed states the same value, and the shop's refund
// sentences where the deal was opened on a refund page of the shop's own site
// (actionstate#4323). Any other stays said as nobody's pick; the refund link
// keeps its own sentence (pickNoteList). On an order that fits the limit the
// rest that did not pause are listed together, naming no source
// (actionstate#4532). paused is whether the check paused on
// one of them.
func cardSellerTerms(w cli.Wording, state dealState, terms dealTerms, events []sealedEvent, r *dealCheckResult) (lines []string, paused bool) {
	shopPage := len(events) > 0 && events[0].Event.Open != nil &&
		ownOrigin(events[0].Event.Open.Terms.Conditions[refundPolicyCondition], onlyDomain(events)) != ""
	var rest []dealcheck.MaterialityAttribute
	var sellers []string
	var others []string
	var refunds string
	picked := slices.Clone(r.Picked)
	for _, a := range withoutTestPick(state, r.Unattributed) {
		name, ok := sellerSet(a.Field)
		switch {
		case name == refundPolicyCondition && ok:
			picked = append(picked, a)
			continue
		case ok && state.sellerTerms[name] != "" && state.sellerTerms[name] == terms.Conditions[name]:
			sellers = append(sellers, sellerTermPhrase(a))
		case name == refundTermsCondition && shopPage && outsideTerm(a.Value) != "":
			refunds = outsideTerm(a.Value)
		case ok && r.orderFits && !pickPausedOn(*r, a.Field):
			others = append(others, sellerTermPhrase(a))
		default:
			rest = append(rest, a)
			continue
		}
		paused = paused || pickPausedOn(*r, a.Field)
	}
	r.Picked, r.Unattributed = picked, rest
	if len(sellers) > 0 {
		lines = append(lines, w.Line("card.pick.seller_terms", cli.V{"terms": strings.Join(sellers, ", ")}))
	}
	if refunds != "" {
		lines = append(lines, w.Line("card.pick.shop_refund_terms", cli.V{"terms": refunds}))
	}
	if len(others) > 0 {
		lines = append(lines, w.Line("card.pick.order_terms", cli.V{"terms": strings.Join(others, ", ")}))
	}
	return lines, paused
}

// saySellerTerms puts cardSellerTerms' lines on the card: among the reasons
// when the check paused on one and there is room for it, else under good to
// know. They are never dropped.
func saySellerTerms(lines []string, paused bool, ask *cli.Ask) {
	if len(lines) == 0 {
		return
	}
	if paused && len(ask.Why) < 2 {
		ask.Why = append(ask.Why, strings.Join(lines, ". "))
		return
	}
	ask.GoodToKnow = strings.TrimSpace(strings.Join(lines, ". ") + ". " + ask.GoodToKnow)
}

// sellerTermPhrase names one of the seller's terms. Its words are text from
// outside, so they are quoted; an account's ending is this device's own.
func sellerTermPhrase(a dealcheck.MaterialityAttribute) string {
	switch {
	case a.Field == fieldTestPayment && a.Value == "yes":
		return pickPhrase(a)
	case a.Field == "conditions."+bankAccountCondition && accountFingerprint.MatchString(a.Value):
		// Never more than the last four, as everywhere on the card.
		return a.Label + " " + a.Value[:len("ending 0000")]
	case a.Field == "conditions."+bankAccountCondition && accountEnding.MatchString(a.Value):
		// Without the words before it ("NatWest ending 6819").
		return a.Label + " ending " + a.Value[len(a.Value)-4:]
	}
	if v := outsideTerm(a.Value); v != "" {
		return a.Label + " " + v
	}
	return a.Label + " (not shown)"
}

// outsideTerm quotes a term's words on one line, at most shopTextMax
// characters, and isolated. Unlike quotedShopText it drops no sign, so a
// term such as "damage < 10%" keeps its meaning: what would end the quotes or
// cannot be seen is written out (escapeSaid).
func outsideTerm(raw string) string {
	out := []rune(strings.Join(strings.Fields(raw), " "))
	if len(out) == 0 {
		return ""
	}
	if len(out) > shopTextMax {
		out = append(out[:shopTextMax-1], '…')
	}
	return "\"⁨" + escapeSaid(string(out)) + "⁩\""
}
