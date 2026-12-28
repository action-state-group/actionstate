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
	// An agreement already sealed is written again as it was (Store.Agree).
	if d, err := s.store.Repair(ctx, dealID); err != nil {
		return libErr(err)
	} else if d != nil && d.OwnAgreementID != "" {
		return nil
	}
	if _, ok := orderTotal(prop.Terms.PriceMinor, statedQuantity(prop.Terms.Quantity)); !ok {
		return cli.InputError("the offer's quantity times its price_minor is no amount an order can come to: check both, and ask for an offer that states them")
	}
	events, err := s.v1Events(ctx, dealID)
	if err != nil {
		return err
	}
	role := prop.Role
	switch {
	case offer.Own:
	case prop.Role == xdealv1.RoleBuyer:
		role = xdealv1.RoleSeller
	default:
		role = xdealv1.RoleBuyer
	}
	bound, field := "the most you will pay", "max_total_minor"
	if role == xdealv1.RoleSeller {
		bound, field = "the lowest price you will take", "min_total_minor"
	}
	note := "`deal note --deal " + dealID + " --kind intent --input FILE`"
	if len(events) == 0 {
		note = "`deal note --deal " + dealID + " --kind intent --input FILE --opening OPENING`"
	}
	noted := false
	for _, se := range events {
		noted = noted || se.Event.Kind == "intent"
	}
	if !noted {
		if !requireNotedRequest {
			return nil
		}
		return s.notAgreed("agree.refused.no_request_"+role, nil, "not agreed: what the person asked for is not noted on this deal. Note it in their own words, with "+bound+" as "+field+
			": "+note+". Leave "+field+" out only if the person said there is no limit; never make one up")
	}
	state, err := foldDeal(events)
	if err != nil {
		return err
	}
	limits := state.limits()
	limit := limits.MaxTotalMinor
	if role == xdealv1.RoleSeller {
		limit = limits.MinTotalMinor
	}
	price, currency, mixed := agreedTotal(prop, role)
	if price == nil {
		if limit == nil {
			return nil
		}
		cur := strings.ToUpper(cli.FirstNonEmpty(limits.Currency, state.open.Terms.Currency, currency))
		// No yes covers this one: a noted limit cannot be taken away.
		return s.notAgreed("agree.refused.no_total", cli.V{"limit": spokenMoney(*limit, cur)},
			fmt.Sprintf("not agreed: the offer states no total, so it cannot be held to %s, %s. Ask for an offer that states the price, 0 if it is free. A noted limit cannot be taken away on this deal: if the price is only set later, start a new deal and leave %s out", bound, formatMoney(*limit, cur), field))
	}
	priceCur := strings.ToUpper(currency)
	// The retail rules admitted the deal against the buyer's limit as it was
	// then, and the pay check reads that one again: a yes since does not raise
	// it, or the deal would be agreed and never paid.
	if role != xdealv1.RoleSeller && !mixed {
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
	if limit == nil {
		return nil
	}
	limitCur := strings.ToUpper(cli.FirstNonEmpty(limits.Currency, state.open.Terms.Currency))
	limitCur, priceCur = cli.FirstNonEmpty(limitCur, priceCur), cli.FirstNonEmpty(priceCur, limitCur)
	ask := ". Ask the person. Only if they say yes, note their new limit with " + note + " and confirm it with `deal note --deal " + dealID +
		" --kind approval --check ID --choice confirm_limits --said WORDS`, ID being that note's capsule_id; then agree again"
	// The person hears the amounts and what to answer; the agent reads the
	// commands in the error.
	said := cli.V{"limit": spokenMoney(*limit, limitCur), "price": spokenMoney(*price, priceCur)}
	listed, owed := listedOverLimit(prop, *limit)
	switch {
	case mixed:
		return s.notAgreed("agree.refused.two_currencies", said, fmt.Sprintf("not agreed: the offer states amounts in two currencies, so it cannot be held to %s, %s. Ask the person, and ask for an offer in one currency", bound, formatMoney(*limit, limitCur)))
	case limitCur != priceCur:
		return s.notAgreed("agree.refused.other_currency", said, fmt.Sprintf("not agreed: the offer is in %s and %s is in %s, so they cannot be compared", priceCur, bound, limitCur)+ask)
	case role != xdealv1.RoleSeller && listed != nil:
		// The listed total, not a larger deposit the limit also reads.
		said["total"], said["owed"] = spokenMoney(*listed, priceCur), spokenMoney(*owed, priceCur)
		return s.notAgreed("agree.refused.over_listed", said, fmt.Sprintf("not agreed: at the listed price the order comes to %s, over %s, %s; the offer's buyer rows owe %s", formatMoney(*listed, priceCur), bound, formatMoney(*limit, limitCur), formatMoney(*owed, priceCur))+ask)
	case role != xdealv1.RoleSeller && *price > *limit:
		return s.notAgreed("agree.refused.over", said, fmt.Sprintf("not agreed: the offer is %s, over %s, %s", formatMoney(*price, priceCur), bound, formatMoney(*limit, limitCur))+ask)
	case role == xdealv1.RoleSeller && *price < *limit:
		return s.notAgreed("agree.refused.below", said, fmt.Sprintf("not agreed: the offer is %s, below %s, %s", formatMoney(*price, priceCur), bound, formatMoney(*limit, limitCur))+ask)
	}
	return nil
}

// notAgreed is `deal agree`'s refusal: msg is the error's text, key the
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

// listedOverOwed speaks both totals of an offer whose buyer rows owe less
// than its price times its quantity, nil for any other: the pay check passes
// a charge up to the listed total, so the person hears the two figures when
// they agree.
func (s *dealSession) listedOverOwed(ctx context.Context, offerDigest string) (func(map[string]any) map[string]any, error) {
	offer, err := s.offerByDigest(ctx, offerDigest)
	if err != nil || offer == nil {
		return nil, err
	}
	prop, ok := proposeOf(offer.Record)
	// Only the buyer is told what they pay.
	if !ok || (prop.Role == xdealv1.RoleBuyer) != offer.Own {
		return nil, nil
	}
	total, owed, currency := rowsUnderListed(prop)
	if owed == nil {
		return nil, nil
	}
	return func(res map[string]any) map[string]any {
		return cli.Speak(res, s.p, func(w cli.Wording) cli.Narration {
			return line(w.Line("agree.note.rows_below", cli.V{"total": spokenMoney(*total, currency), "owed": spokenMoney(*owed, currency)}))
		})
	}, nil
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
