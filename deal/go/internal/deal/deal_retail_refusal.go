package deal

import (
	"context"
	"errors"
	"maps"
	"strconv"
	"strings"
	"time"

	"github.com/action-state-group/actionstate/engine/go/admission"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/spf13/cobra"
)

// retailRequirement is the result's `requirement` when the person's own rules,
// or their answer about them, stopped the command.
const retailRequirement = "retail_rules"

// historyRequirement is it when a History for someone else would carry a
// payment or a shop's name.
const historyRequirement = "history_payments"

// rulesRefusal is a refusal by the person's retail rules, or of a History: the error as printed,
// and the sentence for the person. The core has one sentence for every refusal
// it has no code for, "Something went wrong on this device.", which is wrong
// when the rules said no (capsule-evidence#1090), so the plugin says its own.
type rulesRefusal struct {
	error
	reason string
	// requirement is the result's; "" is retailRequirement.
	requirement string
	// ask is set when the person can still answer: the agent asks, and holds
	// until they do.
	ask *cli.Ask
}

func (r *rulesRefusal) Unwrap() error { return r.error }

// businessKeyPrefix marks a wording key said under the business rules.
const businessKeyPrefix = "business."

// packKey is key as said under p: refusedByRules and refusedOrder read the
// mark, so their callers name the pack once.
func packKey(p *admission.Pack, key string) string {
	if isBusinessPack(p) {
		return businessKeyPrefix + key
	}
	return key
}

// admissionKey is packKey for the pack an admission ran under.
func admissionKey(ev *dealAdmission, key string) string {
	if ev != nil && isBusinessDigest(ev.PackDigest) {
		return businessKeyPrefix + key
	}
	return key
}

// rulesName names the rules in an error for the agent.
func rulesName(business bool) string {
	if business {
		return "business"
	}
	return "retail"
}

// packWords is w as said under the business rules when business: each
// "business." entry stands in for the entry it is named after.
func packWords(w cli.Wording, business bool) cli.Wording {
	if !business {
		return w
	}
	entries := maps.Clone(w.Entries)
	for key, text := range w.Entries {
		if plain, ok := strings.CutPrefix(key, businessKeyPrefix); ok {
			entries[plain] = text
		}
	}
	w.Entries = entries
	return w
}

// refusedByRules is a refusal by the retail rules: msg is the error's text, key
// the wording entry of the sentence for the person.
func (s *dealSession) refusedByRules(key, msg string) error {
	w, _ := cli.ActiveWording(s.p)
	key, business := strings.CutPrefix(key, businessKeyPrefix)
	return &rulesRefusal{error: cli.Hint(cli.ErrRefused, msg), reason: packWords(w, business).Line(key, nil)}
}

// refusedOrder is refusedByRules for an order, with what the person needs to
// know about their money: nothing was ordered or paid before the deal is
// agreed, and nothing was paid after it while no payment was sent. Once one
// was, or when that cannot be read, it says neither.
func (s *dealSession) refusedOrder(ctx context.Context, d *v1Deal, key, msg string) error {
	w, _ := cli.ActiveWording(s.p)
	key, business := strings.CutPrefix(key, businessKeyPrefix)
	w = packWords(w, business)
	reason := w.Line(key, nil) + s.moneyLine(ctx, w, d, "retail.refused.nothing", "retail.refused.nothing_paid")
	return &rulesRefusal{error: cli.Hint(cli.ErrRefused, msg), reason: reason}
}

// moneyLine is refusedOrder's sentence about the person's money, with a space
// before it: the entry nothing before the deal is agreed, unpaid after it while
// no payment was sent, else "".
func (s *dealSession) moneyLine(ctx context.Context, w cli.Wording, d *v1Deal, nothing, unpaid string) string {
	if d.OwnAgreementID == "" {
		return " " + w.Line(nothing, nil)
	}
	if events, err := s.v1Events(ctx, d.DealID); err == nil && !paid(events) {
		return " " + w.Line(unpaid, nil)
	}
	return ""
}

// waitingOrder is an order that cannot be decided yet: an earlier deal with
// the shop has records after its last checkpoint, so its status is unknown. It
// is a wait and not a refusal: it says when the next checkpoint is due, or,
// when the schedule has stopped (as a report's staleness line reads it), that
// waiting alone does not help.
func (s *dealSession) waitingOrder(ctx context.Context, d *v1Deal, err error) error {
	return s.waitingOrderUnder(ctx, d, false, err)
}

// waitingOrderUnder is waitingOrder in the words of the business rules when
// business.
func (s *dealSession) waitingOrderUnder(ctx context.Context, d *v1Deal, business bool, err error) error {
	w, _ := cli.ActiveWording(s.p)
	w = packWords(w, business)
	msg := "this order is not decided yet: " + err.Error()
	line := ""
	now := cli.Clock()
	last, ok, tickErr := s.newestTick(ctx)
	cfg, cfgErr := dealCadenceOf(s.p)
	switch {
	case tickErr != nil || cfgErr != nil:
		// What cannot be read does not show that the schedule stopped.
		line = w.Line("retail.waiting.checkpoint", cli.V{"when": "within about " + checkpointInterval(s.p, spokenInterval)})
		msg += ": the next cadence tick covers it, and when it is due cannot be read here: run the command again in about " + checkpointInterval(s.p, ShortDuration)
	case ok && now.Sub(last.At) <= 2*cfg.Interval:
		in := "now"
		if left := last.DueNext.Sub(now); left > 0 {
			in = "in about " + spokenInterval((left + time.Minute - 1).Truncate(time.Minute))
		}
		line = w.Line("retail.waiting.checkpoint", cli.V{"when": in})
		msg += ": the next cadence tick, due " + last.DueNext.UTC().Format(time.RFC3339) + ", covers it, then run the command again"
	default:
		line = w.Line("retail.waiting.stopped", nil)
		msg += ": no cadence tick was made in the last two intervals, so nothing may be running the schedule: check that `capsulectl --profile " + s.p.Name +
			" cll checkpoint cadence --wait-up-to 5m` runs every 5 minutes (skills/deal/references/setup.md, checkpoint cadence), then run the command again after the next tick"
	}
	return &rulesRefusal{error: cli.InputError(msg), reason: line + s.moneyLine(ctx, w, d, "retail.waiting.nothing", "retail.waiting.nothing_paid")}
}

// paymentSent is whether the deal's steps hold a payment, counted from
// `deal settle --sent` on.
func paymentSent(events []sealedEvent) bool { return paid(events) }

// sayRulesRefusal prints the result object of a rules refusal, which printed
// none, with the reason in the plugin's words: the core never overwrites a
// field that is there. Any other error is returned as it is.
func sayRulesRefusal(c *cobra.Command, p cli.Profile, err error) error {
	var r *rulesRefusal
	if !errors.As(err, &r) {
		return err
	}
	requirement := r.requirement
	if requirement == "" {
		requirement = retailRequirement
	}
	out := cli.Speak(map[string]any{"error": cli.SafeError(err), "requirement": requirement, "reason": r.reason}, p,
		func(cli.Wording) cli.Narration {
			if r.ask != nil {
				return cli.Narration{Voice: cli.VoiceAsk, Say: r.reason, Ask: r.ask}
			}
			return cli.Narration{Voice: cli.VoiceError, Hold: true, Say: r.reason}
		})
	if oerr := cli.Output(c, out); oerr != nil {
		return errors.Join(err, oerr)
	}
	return err
}

// railWouldAdmit is whether how the order is paid is not recorded and is the
// one thing in the way: with the answer the rules need, they admit it.
func railWouldAdmit(p *admission.Pack, in admission.Inputs, business bool) bool {
	if in.Payment.Rail != nil {
		return false
	}
	rail := admission.RailCard
	if business {
		rail = admission.RailInvoice
	}
	in.Payment.Rail = &rail
	return admission.Evaluate(p, in).AdmitsDeal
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
				key := "retail.refused.limit"
				amount := wireMoney(order.Amount, order.Currency)
				if order.offerOwes != "" {
					key, amount = "retail.refused.limit_listed", order.offerListed
				}
				add(key, "retail.refused.next.limit",
					map[string]string{"amount": amount, "limit": wireMoney(l.Amount, l.Currency), "owed": order.offerOwes})
			}
		case "refundable-card":
			// What is missing is said as missing (actionstate#4502). A shop
			// silent on refunds comes first: no answer on the rail helps then.
			key, next := "retail.refused.refundable_card", "retail.refused.next.refundable_card"
			switch rail, refundable := order.Payment.Rail, order.Payment.Refundable; {
			case refundable == nil && (rail == nil || normRail(*rail) == "card"):
				key = "retail.refused.no_refund_word"
			case refundable != nil && *refundable && rail == nil:
				key, next = "retail.refused.no_rail", ""
			}
			// The thresholds are the pack's (see checkoutCauses).
			switch order.Currency {
			case "USD":
				add(key, next, map[string]string{"threshold": "$10"})
			case "BTC":
				add(key, next, map[string]string{"threshold": "10,000 sat"})
			default:
				add(key+"_in", next, map[string]string{"currency": order.Currency})
			}
		case "invoice-with-term":
			if order.Payment.Rail == nil {
				add("retail.refused.no_rail_term", "", nil)
				continue
			}
			add("retail.refused.invoice_with_term", "retail.refused.next.invoice", nil)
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
	return resolveBitcoin(strings.Join(why, " "))
}

// wireMoney is an amount of the rules' inputs as the person reads it.
func wireMoney(amount, currency string) string {
	minor, err := strconv.ParseInt(strings.Replace(amount, ".", "", 1), 10, 64)
	if err != nil {
		return amount + " " + currency
	}
	if currency == msatCurrency {
		return markedMoney(minor, currency)
	}
	return spokenMoney(minor, currency)
}
