package deal

import (
	"fmt"
	"slices"
	"strings"
)

// What an x-deal-v1 report says of the shop's confirmation email (#3826). It
// tells three states apart: none recorded; compared and agreeing, in one line
// that names what was compared; and differences, one line each with both
// values and whose document each is. What could not be compared is said as
// such and never reads as agreement.

// v1Confirmation is one recorded email: the domain whose signature passed, and what it was compared
// on (confirmationComparedAt); Compared is nil when the deal could not be read.
type v1Confirmation struct {
	Step         string          `json:"step"`
	From         string          `json:"from,omitempty"`
	SignedByShop bool            `json:"signed_by_shop"`
	Compared     []comparedValue `json:"compared,omitempty"`
	// KeySupplied says the sender was checked with a key the caller gave,
	// not one looked up (actionstate#4564).
	KeySupplied bool `json:"-"`
}

// v1Confirmations is every confirmation email recorded on the deal, each set
// beside only the steps sealed before it. A cancellation or an email that says
// neither confirms nothing and is not one.
func v1Confirmations(events []sealedEvent) []v1Confirmation {
	var out []v1Confirmation
	for i, se := range events {
		e := se.Event.Evidence
		if e == nil || e.Email == nil || e.Email.Parsed.Kind != "confirmation" {
			continue
		}
		before := withoutOtherEmails(events[:i])
		through := append(slices.Clip(before), se)
		out = append(out, v1Confirmation{
			Step:         se.CapsuleID,
			From:         e.Email.DKIM.signer(),
			SignedByShop: signedByShop(e.Email.DKIM, shopAt(events, se)),
			Compared:     withoutChargeDate(everyDifference(confirmationComparedAt(before, *e, se.Event.At), through, se.CapsuleID)),
			KeySupplied:  e.Email.KeySource == "supplied",
		})
	}
	return out
}

// withoutOtherEmails is events without the emails that confirm nothing: a
// quote's total is not a charge to compare a confirmation with.
func withoutOtherEmails(events []sealedEvent) []sealedEvent {
	return slices.DeleteFunc(slices.Clone(events), func(se sealedEvent) bool {
		e := se.Event.Evidence
		return e != nil && e.Email != nil && e.Email.Parsed.Kind != "confirmation"
	})
}

// withoutChargeDate leaves the charge date uncompared: the only date an email
// gives is its own, which is not the date money was taken (a free trial's
// confirmation is dated before it).
func withoutChargeDate(compared []comparedValue) []comparedValue {
	for i := range compared {
		if compared[i].What == "charged_before_cancel_by" {
			compared[i] = comparedValue{What: compared[i].What, Result: "not_compared"}
		}
	}
	return compared
}

// everyDifference gives each duplicate charge its own entry: confirmationCompared
// joins them (the same amount on two earlier orders) into one
// sentence. A total or a quantity keeps its own sentence, which names the
// price as well as the limit. through ends with the email's own step.
func everyDifference(compared []comparedValue, through []sealedEvent, step string) []comparedValue {
	state, err := foldDeal(through)
	if compared == nil || err != nil {
		return compared
	}
	_, anomalies := merchantReport(through, state)
	var out []comparedValue
	for _, v := range compared {
		if v.Result != "differs" || v.What != "duplicate_charge" {
			out = append(out, v)
			continue
		}
		found := false
		for _, a := range anomalies {
			if a.Kind == v.What && slices.Contains(a.Steps, step) {
				v.Detail, found = a.Text, true
				out = append(out, v)
			}
		}
		// A difference the anomalies do not carry is still a difference.
		if !found {
			out = append(out, v)
		}
	}
	return out
}

const v1NoConfirmation = "No confirmation email from the shop is recorded, so nothing was compared with what you agreed."

// v1ComparedWords is what each comparison is called.
var v1ComparedWords = map[string]string{
	"total":                    "total",
	comparedCheckedTotal:       "the amount checked for this payment",
	"quantity":                 "quantity",
	"charged_before_cancel_by": "charge date",
	"duplicate_charge":         "duplicate charge",
}

// v1ConfirmationSection is the output's "confirmation" member.
type v1ConfirmationSection struct {
	Recorded bool             `json:"recorded"`
	Emails   []v1Confirmation `json:"emails,omitempty"`
	Lines    []string         `json:"lines"`
}

func v1ConfirmationOf(events []sealedEvent) v1ConfirmationSection {
	emails := v1Confirmations(events)
	return v1ConfirmationSection{Recorded: len(emails) > 0, Emails: emails, Lines: v1ConfirmationLines(emails)}
}

// v1ConfirmationLines are the report's sentences over the recorded emails.
func v1ConfirmationLines(confirmations []v1Confirmation) []string {
	if len(confirmations) == 0 {
		return []string{v1NoConfirmation}
	}
	var lines []string
	var supplied []int // the first line of each email checked with a supplied key
	for i, c := range confirmations {
		if c.KeySupplied {
			supplied = append(supplied, len(lines))
		}
		who := "The shop's email"
		if !c.SignedByShop {
			// Not confirmed is all that is known: the deal may name no
			// domain for the shop.
			who = "An email not confirmed as the shop's"
			if c.From != "" {
				who = "An email signed by " + c.From + ", not confirmed as the shop's"
			}
		}
		if len(confirmations) > 1 {
			who += fmt.Sprintf(" (email %d of %d)", i+1, len(confirmations))
		}
		if len(c.Compared) == 0 {
			lines = append(lines, who+": nothing could be compared with this deal.")
			continue
		}
		var agrees, notCompared []string
		for _, v := range c.Compared {
			what := v1ComparedWords[v.What]
			if what == "" {
				what = v.What
			}
			switch {
			case v.What == comparedCheckedTotal && v.Result == "match":
				lines = append(lines, who+": its total, "+v.Confirmed+", is the amount checked for this payment.")
				continue
			case v.Result == "not_compared" && v.Detail != "":
				lines = append(lines, who+", "+what+": "+strings.TrimSuffix(v.Detail, ".")+".")
				continue
			}
			switch v.Result {
			case "match":
				agrees = append(agrees, what)
			case "within_limit":
				// Under a limit is not agreement with a price.
				lines = append(lines, who+": the "+what+" is within your limit; the deal records no price to compare it with.")
			case "none_found":
				// Finding none is not agreement with anything.
				lines = append(lines, who+": no "+what+" found among the confirmations and payments recorded before this email.")
			case "differs":
				lines = append(lines, who+" differs on "+what+": "+strings.TrimSuffix(v.Detail, ".")+".")
			default:
				notCompared = append(notCompared, what)
			}
		}
		if len(agrees) > 0 {
			lines = append(lines, who+" was compared and agrees on: "+strings.Join(agrees, ", ")+".")
		}
		if len(notCompared) > 0 {
			lines = append(lines, who+", not compared: "+strings.Join(notCompared, ", ")+".")
		}
	}
	for _, n := range supplied {
		if n < len(lines) {
			lines[n] = strings.TrimSuffix(lines[n], ".") + "; the sender was checked with a key given in a file, not looked up, so the sender is not confirmed."
		}
	}
	return lines
}
