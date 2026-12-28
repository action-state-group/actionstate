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
// on (confirmationCompared); Compared is nil when the deal could not be read.
type v1Confirmation struct {
	Step         string          `json:"step"`
	From         string          `json:"from,omitempty"`
	SignedByShop bool            `json:"signed_by_shop"`
	Compared     []comparedValue `json:"compared,omitempty"`
}

// v1Confirmations is every email recorded on the deal, each set beside only
// the steps sealed before it.
func v1Confirmations(events []sealedEvent) []v1Confirmation {
	var out []v1Confirmation
	for i, se := range events {
		e := se.Event.Evidence
		if e == nil || e.Email == nil {
			continue
		}
		out = append(out, v1Confirmation{
			Step:         se.CapsuleID,
			From:         e.Email.DKIM.signer(),
			SignedByShop: signedByShop(e.Email.DKIM, shopAt(events, se)),
			Compared:     everyDifference(confirmationCompared(events[:i], *e), events[:i+1], se.CapsuleID),
		})
	}
	return out
}

// everyDifference gives each difference its own entry: confirmationCompared
// joins a kind's findings (the same amount on two earlier orders) into one
// sentence. through ends with the email's own step.
func everyDifference(compared []comparedValue, through []sealedEvent, step string) []comparedValue {
	state, err := foldDeal(through)
	if compared == nil || err != nil {
		return compared
	}
	_, anomalies := merchantReport(through, state)
	kind := map[string]string{"total": "charged_differs", "quantity": "quantity_differs",
		"charged_before_cancel_by": "charged_before_cancel_by", "duplicate_charge": "duplicate_charge"}
	var out []comparedValue
	for _, v := range compared {
		if v.Result != "differs" {
			out = append(out, v)
			continue
		}
		found := false
		for _, a := range anomalies {
			if a.Kind == kind[v.What] && slices.Contains(a.Steps, step) {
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
	for i, c := range confirmations {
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
			switch v.Result {
			case "match":
				agrees = append(agrees, what)
			case "within_limit":
				agrees = append(agrees, what+" (within your limit)")
			case "none_found":
				agrees = append(agrees, what+" (none found)")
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
	return lines
}
