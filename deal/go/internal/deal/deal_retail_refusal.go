package deal

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// retailRequirement is the result's `requirement` when the person's own rules,
// or their answer about them, stopped the command.
const retailRequirement = "retail_rules"

// rulesRefusal is a refusal by the person's retail rules: the error as printed,
// and the sentence for the person. The core has one sentence for every refusal
// it has no code for, "Something went wrong on this device.", which is wrong
// when the rules said no (capsule-evidence#1090), so the plugin says its own.
type rulesRefusal struct {
	error
	reason string
}

func (r *rulesRefusal) Unwrap() error { return r.error }

// refusedByRules is a refusal by the retail rules: msg is the error's text, key
// the wording entry of the sentence for the person.
func (s *dealSession) refusedByRules(key, msg string) error {
	w, _ := cli.ActiveWording(s.p)
	return &rulesRefusal{cli.Hint(cli.ErrRefused, msg), w.Line(key, nil)}
}

// refusedOrder is refusedByRules for an order, with what the person needs to
// know about their money: nothing was ordered or paid before the deal is
// agreed, and nothing was paid after it while no payment was sent. Once one
// was, or when that cannot be read, it says neither.
func (s *dealSession) refusedOrder(ctx context.Context, d *v1Deal, key, msg string) error {
	w, _ := cli.ActiveWording(s.p)
	reason := w.Line(key, nil)
	if d.OwnAgreementID == "" {
		reason += " " + w.Line("retail.refused.nothing", nil)
	} else if events, err := s.v1Events(ctx, d.DealID); err == nil && !paymentSent(events) {
		reason += " " + w.Line("retail.refused.nothing_paid", nil)
	}
	return &rulesRefusal{cli.Hint(cli.ErrRefused, msg), reason}
}

// paymentSent is whether the deal's steps hold a payment, counted from
// `deal settle --sent` on.
func paymentSent(events []sealedEvent) bool {
	return slices.ContainsFunc(events, func(e sealedEvent) bool {
		return e.Event.Kind == "act" && e.Event.Act != nil && e.Event.Act.Action == "pay"
	})
}

// sayRulesRefusal prints the result object of a rules refusal, which printed
// none, with the reason in the plugin's words: the core never overwrites a
// field that is there. Any other error is returned as it is.
func sayRulesRefusal(c *cobra.Command, p cli.Profile, err error) error {
	var r *rulesRefusal
	if !errors.As(err, &r) {
		return err
	}
	out := cli.Speak(map[string]any{"error": cli.SafeError(err), "requirement": retailRequirement, "reason": r.reason}, p,
		func(cli.Wording) cli.Narration {
			return cli.Narration{Voice: cli.VoiceError, Hold: true, Say: r.reason}
		})
	if oerr := cli.Output(c, out); oerr != nil {
		return errors.Join(err, oerr)
	}
	return err
}

// refusedOrderReason says why the rules do not admit an order: every row that
// decided it, so the person does not clear one and then meet the next, and
// what they can do only when it is the one thing in the way (Sherlock, #1715).
func refusedOrderReason(w cli.Wording, dec admission.Decision, order retailWire, card *servedCard) string {
	var why []string
	next := ""
	add := func(key, nextKey string, v map[string]string) {
		why = append(why, w.Line(key, v))
		if nextKey != "" {
			next = w.Line(nextKey, v)
		}
	}
	cardSaid := false
	for _, r := range dec.Rows {
		// Of several failed rows that decide NO, the evaluator marks only the
		// first: a failed row counts whatever its effect.
		if r.Result != admission.Fail && (r.Effect == "" || r.Effect == "none") {
			continue
		}
		switch r.Row {
		case "deny-list":
			add("retail.refused.denied", "", nil)
		case "adverse-adjudication":
			add("retail.refused.ruling", "", nil)
		case "no-conflicting-deal":
			add("retail.refused.conflicting", "", nil)
		case "buyer-limit":
			switch l := order.BuyerLimit; {
			case l == nil:
				add("retail.refused.no_limit", "", nil)
			case l.Currency != order.Currency:
				add("retail.refused.currency", "retail.refused.next.currency", map[string]string{"currency": order.Currency, "limit": l.Currency})
			default:
				add("retail.refused.limit", "retail.refused.next.limit",
					map[string]string{"amount": wireMoney(order.Amount, order.Currency), "limit": wireMoney(l.Amount, l.Currency)})
			}
		case "refundable-card":
			// The thresholds are the pack's (see checkoutCauses).
			switch order.Currency {
			case "USD":
				add("retail.refused.refundable_card", "retail.refused.next.refundable_card", map[string]string{"threshold": "$10"})
			case "BTC":
				add("retail.refused.refundable_card", "retail.refused.next.refundable_card", map[string]string{"threshold": "10,000 sat"})
			default:
				add("retail.refused.refundable_card_in", "retail.refused.next.refundable_card", map[string]string{"currency": order.Currency})
			}
		case "card-verified", cardFreshRow, "disputes-against":
			if cardSaid || card == nil || card.Reason == "" {
				continue
			}
			cardSaid = true
			key := "retail.refused.card"
			if card.State == servedCardUntied {
				key = "retail.refused.card_unchecked"
			}
			add(key, "", map[string]string{"why": card.Reason})
		}
	}
	if len(why) == 0 {
		add("retail.refused.other", "", nil)
	}
	why = append(why, w.Line("retail.refused.nothing", nil))
	if len(why) == 2 && next != "" {
		why = append(why, next)
	}
	return strings.Join(why, " ")
}

// wireMoney is an amount of the rules' inputs as the person reads it.
func wireMoney(amount, currency string) string {
	minor, err := strconv.ParseInt(strings.Replace(amount, ".", "", 1), 10, 64)
	if err != nil {
		return amount + " " + currency
	}
	if currency == msatCurrency && minor%1000 == 0 {
		return strconv.FormatInt(minor/1000, 10) + " sat"
	}
	return formatMoney(minor, currency)
}
