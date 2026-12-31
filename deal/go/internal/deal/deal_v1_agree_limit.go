package deal

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// requireNotedRequest is on in the command. The package's tests that are
// about what follows an agreement turn it off, rather than note a request on
// each of their deals; TestAgreeHoldsThePersonsPriceLimit turns it on.
var requireNotedRequest = true

// agreementWithinLimits refuses an agreement the person was not asked about
// (actionstate#3499): one on a deal whose request is not noted, and one whose
// price is above the most a buyer will pay, or below the least a seller will
// take, as the deal's notes have it in force. The one yes is the person's
// confirm_limits on an intent note. While a limit is noted it also refuses an
// offer with no total, which no yes covers (actionstate#3650).
func (s *dealSession) agreementWithinLimits(ctx context.Context, offerDigest string) error {
	offer, err := s.offerByDigest(ctx, offerDigest)
	if err != nil || offer == nil {
		return err // Agree says what is wrong with the offer
	}
	prop, ok := proposeOf(offer.Record)
	if !ok {
		return nil // Agree says it is not an offer
	}
	dealID := offer.Record.Block.DealID
	// The limit agreed under is held to the sealed records, before anything a
	// stopped run left is appended (actionstate#4319).
	events, err := s.decide(ctx, dealID)
	if err != nil {
		return err
	}
	// An agreement already sealed is written again as it was (Store.Agree).
	if d, err := s.store.Repair(ctx, dealID); err != nil {
		return libErr(err)
	} else if d != nil && d.OwnAgreementID != "" {
		return nil
	}
	if _, ok := orderTotal(prop.Terms.PriceMinor, statedQuantity(prop.Terms.Quantity)); !ok {
		return cli.InputError("the offer's quantity times its price_minor is no amount an order can come to: check both, and ask for an offer that states them")
	}
	role := prop.Role
	switch {
	case offer.Own:
	case prop.Role == xdealv1.RoleBuyer:
		role = xdealv1.RoleSeller
	default:
		role = xdealv1.RoleBuyer
	}
	bound, field := boundWords(role)
	noted := false
	for _, se := range events {
		noted = noted || se.Event.Kind == "intent"
	}
	if !noted {
		if !requireNotedRequest {
			return nil
		}
		return s.notAgreed("agree.refused.no_request_"+role, nil, "not agreed: what the person asked for is not noted on this deal. Note it in their own words, with "+bound+" as "+field+
			": "+noteCommand(dealID, len(events) == 0)+". Leave "+field+" out only if the person said there is no limit; never make one up")
	}
	held, err := s.limitInForce(ctx, dealID, prop, role)
	if err != nil {
		return err
	}
	price, currency, mixed := agreedTotal(prop, role)
	// The retail rules admitted the deal against the buyer's limit as it was
	// then, and the pay check reads that one again: a yes since does not raise
	// it, or the deal would be agreed and never paid.
	if role != xdealv1.RoleSeller && !mixed && price != nil {
		priceCur := strings.ToUpper(currency)
		admitted, err := s.retailAdmissionUnderWay(ctx, dealID)
		if err != nil {
			return err
		}
		for i, se := range events {
			// The admission that admitted: a refused attempt before it set no limit.
			if admitted == nil || se.Event.Admission == nil || se.Event.Admission.AdmitDigest == "" {
				continue
			}
			then, err := foldDeal(events[:i+1])
			if err != nil {
				return err
			}
			m, cur := then.limits().MaxTotalMinor, strings.ToUpper(cli.FirstNonEmpty(then.limits().Currency, then.open.Terms.Currency, priceCur))
			if m != nil && cur == priceCur && *price > *m {
				return s.notAgreed(admissionKey(se.Event.Admission, "agree.refused.over_admitted"), cli.V{"limit": spokenMoney(*m, cur), "price": spokenMoney(*price, priceCur)},
					fmt.Sprintf("not agreed: the offer is %s, over %s the %s rules admitted this deal against, %s. Ask the person. A new limit does not change this deal: ask for an offer within it, on a new deal", formatMoney(*price, priceCur), bound, rulesName(isBusinessDigest(se.Event.Admission.PackDigest)), formatMoney(*m, cur)))
			}
			break
		}
	}
	return s.pastLimits(prop, role, held, agreeRefusal)
}

// counterWithinLimit refuses a counter-offer past the limit in force on the
// deal it answers (actionstate#4285). A first offer opens its own deal, on
// which nothing can have been noted yet.
func (s *dealSession) counterWithinLimit(ctx context.Context, body *xdealv1.ProposeBody) error {
	if body.CounterTo == nil {
		return nil
	}
	answered, err := s.offerByDigest(ctx, body.CounterTo.Digest)
	if err != nil || answered == nil {
		return err
	}
	prop, ok := proposeOf(answered.Record)
	if !ok {
		return nil
	}
	held, err := s.limitInForce(ctx, answered.Record.Block.DealID, prop, body.Role)
	if err != nil {
		return err
	}
	return s.pastLimits(body, body.Role, held, offerRefusal)
}

// heldLimit is the limit in force on one side of a deal and the deal whose
// notes set it, which is where the person's new figure is noted.
type heldLimit struct {
	amount   *int64
	currency string
	dealID   string
}

// limitInForce is the most role's side will pay, or the least it will take, on
// the deal whose offer is prop: what the deal's own notes say, and what the
// deals behind its counter_to chain say, the stricter figure holding. A deal
// on which the person confirmed a change of the figure or its currency reads
// nothing behind it. Figures in two currencies cannot be compared, so both
// hold: one entry per currency. The chain is followed through the offers this
// store holds.
func (s *dealSession) limitInForce(ctx context.Context, dealID string, prop *xdealv1.ProposeBody, role string) ([]heldLimit, error) {
	var held []heldLimit
	events, err := s.v1Events(ctx, dealID)
	if err != nil {
		return nil, err
	}
	if len(events) > 0 {
		state, err := foldDeal(events)
		if err != nil {
			return nil, err
		}
		limits := state.limits()
		if amount := boundOf(limits, role); amount != nil {
			held = []heldLimit{{amount, strings.ToUpper(limits.Currency), dealID}}
		}
	}
	if prop.CounterTo == nil {
		return held, nil
	}
	confirmed, err := confirmedBound(events, role)
	if err != nil || confirmed {
		return held, err
	}
	answered, err := s.offerByDigest(ctx, prop.CounterTo.Digest)
	if err != nil || answered == nil {
		return held, err
	}
	before, ok := proposeOf(answered.Record)
	if !ok {
		return held, nil
	}
	behind, err := s.limitInForce(ctx, answered.Record.Block.DealID, before, role)
	if err != nil {
		return nil, err
	}
	for _, b := range behind {
		held = addLimit(held, b, role)
	}
	return held, nil
}

// addLimit adds behind to held: beside the entries in another currency, and
// otherwise as one with the entry of its currency, the figure that holds
// role's side tighter and whichever currency is named.
func addLimit(held []heldLimit, behind heldLimit, role string) []heldLimit {
	for i, own := range held {
		if own.currency != "" && behind.currency != "" && own.currency != behind.currency {
			continue
		}
		currency := cli.FirstNonEmpty(own.currency, behind.currency)
		if role == xdealv1.RoleSeller && *behind.amount > *own.amount || role != xdealv1.RoleSeller && *behind.amount < *own.amount {
			held[i] = behind
		}
		held[i].currency = currency
		return held
	}
	return append(held, behind)
}

// confirmedBound says the person said yes, on this deal, to a change of role's
// bound or its currency. A yes to an action or a delegation carries both over
// unchanged and is not one. A sealed limit set holds no currency, so each yes
// is read off the deal's state before and after it.
func confirmedBound(events []sealedEvent, role string) (bool, error) {
	for i, se := range events {
		a := se.Event.Approval
		if se.Event.Kind != "approval" || a == nil || !a.Proceed || a.Limits == nil {
			continue
		}
		before, err := foldDeal(events[:i])
		if err != nil {
			return false, err
		}
		after, err := foldDeal(events[:i+1])
		if err != nil {
			return false, err
		}
		was, is := before.limits(), after.limits()
		figure, next := boundOf(was, role), boundOf(is, role)
		if next != nil && (figure == nil || *figure != *next || !strings.EqualFold(was.Currency, is.Currency)) {
			return true, nil
		}
	}
	return false, nil
}

func boundOf(l dealLimitSet, role string) *int64 {
	if role == xdealv1.RoleSeller {
		return l.MinTotalMinor
	}
	return l.MaxTotalMinor
}

func boundWords(role string) (said, field string) {
	if role == xdealv1.RoleSeller {
		return "the lowest price you will take", "min_total_minor"
	}
	return "the most you will pay", "max_total_minor"
}

func noteCommand(dealID string, opening bool) string {
	if opening {
		return "`deal note --deal " + dealID + " --kind intent --input FILE --opening OPENING`"
	}
	return "`deal note --deal " + dealID + " --kind intent --input FILE`"
}

// refusal is how a command words a price past a limit: its own sentences
// for the person, and what the agent reads before and after.
type refusal struct{ keys, not, again string }

var (
	agreeRefusal = refusal{"agree.refused.", "not agreed", "then agree again"}
	offerRefusal = refusal{"offer.refused.", "not sent", "then run `deal offer` again"}
)

// pastLimits refuses an offer past any of the limits held.
func (s *dealSession) pastLimits(prop *xdealv1.ProposeBody, role string, held []heldLimit, say refusal) error {
	// With no currency of its own the offer's figure would be read in each
	// limit's currency in turn.
	if price, currency, _ := agreedTotal(prop, role); len(held) > 1 && price != nil && currency == "" {
		bound, _ := boundWords(role)
		return cli.InputError(fmt.Sprintf("the offer names no currency, and %s is held in %s and in %s: ask for an offer that states its currency", bound, held[0].currency, held[1].currency))
	}
	for _, h := range held {
		if err := s.pastLimit(prop, role, h, say); err != nil {
			return err
		}
	}
	return nil
}

// pastLimit refuses an offer role's side may not make or take under held, nil
// otherwise. again is what to do once a new limit is confirmed.
func (s *dealSession) pastLimit(prop *xdealv1.ProposeBody, role string, held heldLimit, say refusal) error {
	limit := held.amount
	bound, field := boundWords(role)
	price, currency, mixed := agreedTotal(prop, role)
	if price == nil {
		cur := strings.ToUpper(cli.FirstNonEmpty(held.currency, currency))
		// No yes covers this one: a noted limit cannot be taken away.
		return s.notAgreed(say.keys+"no_total", cli.V{"limit": spokenMoney(*limit, cur)},
			fmt.Sprintf(say.not+": the offer states no total, so it cannot be held to %s, %s. Ask for an offer that states the price, 0 if it is free. A noted limit cannot be taken away on this deal: if the price is only set later, start a new deal and leave %s out", bound, formatMoney(*limit, cur), field))
	}
	priceCur := strings.ToUpper(currency)
	limitCur := cli.FirstNonEmpty(held.currency, priceCur)
	priceCur = cli.FirstNonEmpty(priceCur, limitCur)
	ask := ". Ask the person. Only if they say yes, note their new limit with " + noteCommand(held.dealID, false) + " and confirm it with `deal note --deal " + held.dealID +
		" --kind approval --check ID --choice confirm_limits --said WORDS`, ID being that note's capsule_id; " + say.again
	// The person hears the amounts and what to answer; the agent reads the
	// commands in the error.
	said := cli.V{"limit": spokenMoney(*limit, limitCur), "price": spokenMoney(*price, priceCur)}
	listed, owed := listedOverLimit(prop, *limit)
	switch {
	case mixed:
		return s.notAgreed(say.keys+"two_currencies", said, fmt.Sprintf(say.not+": the offer states amounts in two currencies, so it cannot be held to %s, %s. Ask the person, and ask for an offer in one currency", bound, formatMoney(*limit, limitCur)))
	case limitCur != priceCur:
		return s.notAgreed(say.keys+"other_currency", said, fmt.Sprintf(say.not+": the offer is in %s and %s is in %s, so they cannot be compared", priceCur, bound, limitCur)+ask)
	case role != xdealv1.RoleSeller && listed != nil:
		// The listed total, not a larger deposit the limit also reads.
		said["total"], said["owed"] = spokenMoney(*listed, priceCur), spokenMoney(*owed, priceCur)
		return s.notAgreed(say.keys+"over_listed", said, fmt.Sprintf(say.not+": at the listed price the order comes to %s, over %s, %s; the offer's buyer rows owe %s", formatMoney(*listed, priceCur), bound, formatMoney(*limit, limitCur), formatMoney(*owed, priceCur))+ask)
	case role != xdealv1.RoleSeller && *price > *limit:
		return s.notAgreed(say.keys+"over", said, fmt.Sprintf(say.not+": the offer is %s, over %s, %s", formatMoney(*price, priceCur), bound, formatMoney(*limit, limitCur))+ask)
	case role == xdealv1.RoleSeller && *price < *limit:
		return s.notAgreed(say.keys+"below", said, fmt.Sprintf(say.not+": the offer is %s, below %s, %s", formatMoney(*price, priceCur), bound, formatMoney(*limit, limitCur))+ask)
	}
	return nil
}

// notAgreed is a refusal over a limit: msg is the error's text, key the
// wording entry of the sentence for the person.
func (s *dealSession) notAgreed(key string, v cli.V, msg string) error {
	w, _ := cli.ActiveWording(s.p)
	return &rulesRefusal{error: cli.Hint(cli.ErrRefused, msg), reason: w.Line(key, v), requirement: "input"}
}

// agreedTotal is what the offer has the buyer pay, as role is held to it: the
// terms' price_minor times their quantity (orderTotal) and the sum of the amounts the buyer's rows owe, which an
// offer may state instead or besides. Where the two differ, a buyer is held to
// the larger and a seller to the smaller. A buyer is also held to a deposit
// larger than both. A row that owes less than nothing takes nothing off. nil
// when the offer states no amount; mixed says it states
// amounts in two currencies, which no limit can be held against.
func agreedTotal(prop *xdealv1.ProposeBody, role string) (held *int64, currency string, mixed bool) {
	rows, currency, mixed := buyerRows(prop)
	held, _ = orderTotal(prop.Terms.PriceMinor, statedQuantity(prop.Terms.Quantity))
	if rows != nil && (held == nil || role == xdealv1.RoleSeller && *rows < *held || role != xdealv1.RoleSeller && *rows > *held) {
		held = rows
	}
	if dep := prop.Terms.DepositMinor; role != xdealv1.RoleSeller && dep != nil && (held == nil || *dep > *held) {
		held = dep
	}
	return held, currency, mixed
}

// buyerRows is the sum of the amounts the buyer's rows owe, nil when they owe
// none, in the terms' currency or else the rows'; mixed says they are not one.
func buyerRows(prop *xdealv1.ProposeBody) (rows *int64, currency string, mixed bool) {
	currency = prop.Terms.Currency
	for _, r := range prop.TermsRows.Rows {
		var owed struct {
			AmountMinor *int64 `json:"amount_minor"`
			Currency    string `json:"currency"`
		}
		if r.OwedBy != xdealv1.RoleBuyer || json.Unmarshal(r.Owed, &owed) != nil || owed.AmountMinor == nil || *owed.AmountMinor < 0 {
			continue
		}
		if currency == "" {
			currency = owed.Currency
		} else if owed.Currency != "" && !strings.EqualFold(owed.Currency, currency) {
			mixed = true
		}
		sum := *owed.AmountMinor
		if rows != nil {
			// Neither is below zero. A sum past the type stays at its top, over any limit.
			sum += min(*rows, math.MaxInt64-sum)
		}
		rows = &sum
	}
	return rows, currency, mixed
}

// listedOverLimit is the listed total and what the buyer's rows owe, when the
// rows owe less and the listed total is over limit, nils otherwise: a refusal
// then says both figures.
func listedOverLimit(prop *xdealv1.ProposeBody, limit int64) (total, owed *int64) {
	if total, owed, _ := rowsUnderListed(prop); owed != nil && *total > limit {
		return total, owed
	}
	return nil, nil
}

// agreementSaid is what `deal agree` says to the person, nil when it says
// nothing: both totals of an offer whose buyer rows owe less than its price
// times its quantity, since the pay check passes a charge up to the listed
// total; and the records that no deal can be told for.
func (s *dealSession) agreementSaid(ctx context.Context, offerDigest string) (func(map[string]any) map[string]any, error) {
	offer, err := s.offerByDigest(ctx, offerDigest)
	if err != nil || offer == nil {
		return nil, err
	}
	var total, owed *int64
	currency := ""
	// Only the buyer is told what they pay.
	if prop, ok := proposeOf(offer.Record); ok && (prop.Role == xdealv1.RoleBuyer) == offer.Own {
		total, owed, currency = rowsUnderListed(prop)
	}
	unplaced := s.unplacedLines()
	if owed == nil && len(unplaced) == 0 {
		return nil, nil
	}
	return func(res map[string]any) map[string]any {
		return cli.Speak(res, s.p, func(w cli.Wording) cli.Narration {
			var lines []string
			if owed != nil {
				lines = append(lines, w.Line("agree.note.rows_below", cli.V{"total": spokenMoney(*total, currency), "owed": spokenMoney(*owed, currency)}))
			}
			return line(append(lines, unplaced...)...)
		})
	}, nil
}

// unplacedLines says, for each record in s.uncompared, that it is missing, that
// no deal can be told for it, and what that means for the person's yes.
func (s *dealSession) unplacedLines() []string {
	lines := make([]string, len(s.uncompared))
	for i, id := range s.uncompared {
		lines[i] = "A record (" + id + ") is missing on this computer, and I can't tell which deal it belonged to. " +
			"If it was a payment, your running total is too low and this order may already be paid. Check your bank or card before you say yes."
	}
	return lines
}

// rowsUnderListed is the listed total (price times quantity) and what the buyer's rows owe, when the rows owe less; nils otherwise.
func rowsUnderListed(prop *xdealv1.ProposeBody) (total, owed *int64, currency string) {
	rows, currency, mixed := buyerRows(prop)
	q := statedQuantity(prop.Terms.Quantity)
	total, ok := orderTotal(prop.Terms.PriceMinor, q)
	if mixed || !ok || rows == nil || total == nil || *rows >= *total {
		return nil, nil, ""
	}
	return total, rows, strings.ToUpper(currency)
}

// refuseTotalAsPrice refuses an offer of several pieces whose price per piece
// is what the buyer's rows owe for all of them: the order's total typed where
// the price of one goes (actionstate#4515). Any other difference between the
// two is the offer's to make (a discount, tax, delivery, a fee), and an offer
// whose rows owe no amount states no total to compare.
func refuseTotalAsPrice(prop *xdealv1.ProposeBody) error {
	// Compared before the multiplication, which a figure this wrong can take
	// past any amount.
	owed, currency, mixed := buyerRows(prop)
	q, price := statedQuantity(prop.Terms.Quantity), prop.Terms.PriceMinor
	if mixed || owed == nil || price == nil || q < 2 || *owed != *price || *price == 0 ||
		prop.Terms.DepositMinor != nil && *owed == *prop.Terms.DepositMinor {
		return nil
	}
	currency = strings.ToUpper(currency)
	comesTo := "more than any amount"
	if total, ok := orderTotal(price, q); ok && total != nil {
		comesTo = spokenMoney(*total, currency)
	}
	return cli.InputError(fmt.Sprintf("terms.price_minor is the price of one piece and terms.quantity is %d, which comes to %s, but the buyer's terms_rows owe %s: "+
		"that is the figure given as the price of one. Put the price of one piece in terms.price_minor, or the total in terms_rows and no price_minor",
		q, comesTo, spokenMoney(*owed, currency)))
}

// offerOwesField marks the promised_ask difference raised for an offer whose
// rows owe less than its listed total: its text is what the card says.
const offerOwesField = "offer_owes"

// offerFactsSep separates the card's facts.
const offerFactsSep = " · "

// offerUnderListed is what the card of a payment on a v1 deal says the offer
// has the buyer pay, when that is less than the listed total; "" otherwise.
func (s *dealSession) offerUnderListed(ctx context.Context, dealID, action string) (string, error) {
	if !s.v1 || action != "pay" {
		return "", nil
	}
	d, err := s.v1DealOf(ctx, dealID)
	if err != nil || d == nil || d.OfferDigest == "" {
		return "", err
	}
	offer, err := s.offerByDigest(ctx, d.OfferDigest)
	if err != nil || offer == nil {
		return "", libErr(err)
	}
	prop, ok := proposeOf(offer.Record)
	if !ok {
		return "", nil
	}
	total, owed, currency := rowsUnderListed(prop)
	if owed == nil {
		return "", nil
	}
	w, _ := cli.ActiveWording(s.p)
	// Both figures, written as the card writes money.
	// Two facts, so the card can drop the listed total when it has said it.
	return w.Line("card.facts.offer_listed", cli.V{"total": markedMoney(*total, currency)}) + offerFactsSep +
		w.Line("card.facts.offer_owes", cli.V{"owed": markedMoney(*owed, currency)}), nil
}

// sayOfferOwes puts the offer's figure on the difference that paused for it.
func sayOfferOwes(r *dealCheckResult, owes string) {
	for i := range r.Differences {
		if d := &r.Differences[i]; owes != "" && d.Rule == "promised_ask" && d.Field == "" {
			d.Field, d.Text = offerOwesField, owes
		}
	}
}
