// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// An "each" that follows an amount belongs to that amount, never to the one
// after it.
func TestALineTotalAfterAUnitPriceIsNotCalledAUnitPrice(t *testing.T) {
	unit := int64(80000)
	for _, line := range []string{
		"50 x Laptop at $800.00 each: $40,000.00",
		"50 x Laptop at 800.00 USD each, USD 40,000.00",
	} {
		read := paperAmounts(line, 4000000, &unit, "USD", "")
		assert.True(t, read.equal, line)
		assert.Empty(t, read.wrongUnit, line)
	}
	// A price said after "each" is still a unit price.
	for _, line := range []string{"50 laptops, each $900.00", "Qty 50 each $900.00", "at $800.00 each, unit price $900.00"} {
		read := paperAmounts(line, 4000000, &unit, "USD", "")
		assert.NotEmpty(t, read.wrongUnit, line)
	}
}

// The neighbours of the same rule: what cannot be placed is never read as a
// difference.
func TestAnAmountThatCannotBePlacedIsNotADifference(t *testing.T) {
	unit := int64(80000)
	read := func(text string) amountsRead { return paperAmounts(text, 4000000, &unit, "USD", "") }
	differs := func(r amountsRead) bool {
		return len(r.wrongUnit) > 0 && !r.unitSeen || len(r.wrongTotal) > 0 && !r.equal
	}
	for _, text := range []string{
		"50 x Laptop at $800.00 per unit: $40,000.00",
		"50 x Laptop at $800.00 apiece, $40,000.00",
		"$40,000.00 for 50 laptops, each at $800.00",
		"Line total $40,000.00, unit price $800.00",
		"Each laptop is covered. Order total: $40,000.00",
		"Price each and total: $40,000.00",
		"Deposit paid: $5,000.00",
		"Balance due: $35,000.00",
		"You pay the $5,000.00 deposit",
		"Sales tax charged: $3,300.00",
		"VAT (20%): $8,000.00",
		"Please pay a deposit of $5,000.00",
		"Shipping per unit: $10.00",
		"Shipping: $10.00 per unit",
		"Shipping (per unit): $10.00",
		"$40,000.00\n/unit",
		"Tax per unit: $66.00",
		"Total price per unit: $800.00",
		"$40,000.00\nper unit",
		"Please pay the $5,000.00\ndeposit",
		"$40,000.00\nEach laptop is covered.",
		"50 x Laptop at $800.00 each: $40,000.00\n10 x Mouse at $20.00 each: $200.00\nTotal: $40,200.00",
	} {
		assert.False(t, differs(read(text)), text)
	}
	// What is plainly another price or total still is.
	for _, text := range []string{
		"each at $900.00",
		"per unit: $900.00",
		"Total: $45,000.00",
		"Total including tax: $45,000.00",
		"Amount due incl VAT: $45,000.00",
		"Pay $45,000.00",
		"Total price per unit: $40,000.00",
		"Unit price before tax: $900.00\nOrder total: $40,000.00",
		"Unit price plus shipping: $900.00",
		"Please remit $35,000.00\nTax included.",
	} {
		assert.True(t, differs(read(text)), text)
	}
	assert.False(t, read("$40,000.00\n/unit").equal)
	// A wrapped unit word leaves the figure unplaced, never the total.
	assert.False(t, read("$40,000.00\nper unit").equal)
}

// An amount that could be another payment still asks when the agreed total
// stands beside it.
func TestAnUnplacedPaymentAsksBesideTheAgreedTotal(t *testing.T) {
	unit := int64(80000)
	for _, text := range []string{
		"Order total: $40,000.00\nPlease remit $35,000.00\nEach laptop is covered.",
		"Order total: $40,000.00\nPlease remit $35,000.00 deposit",
		"Order total: $40,000.00\nBalance due: $35,000.00",
		"Order total: $40,000.00\nShipping per unit: $10.00",
		"50 laptops at $800.00 each: €40,000.00\nOrder total: $40,000.00",
	} {
		read := paperAmounts(text, 4000000, &unit, "USD", "")
		assert.True(t, read.equal && (len(read.wrongTotal) > 0 || read.over || read.unplaced), text)
	}
}

// A filed invoice with another price is named on the payment's card and asked
// about, though the payment is stated at the agreed amount, and whether the
// invoice was handed to the check or noted.
func TestThePaymentNamesTheFiledPapersPrice(t *testing.T) {
	for _, way := range []string{"paper", "note"} {
		for body, named := range map[string][]string{
			"50 x Laptop at $880.00 each\r\nTotal: $44,000.00\r\n": {"which states $880.00, $44,000.00, agreed $800.00 and $40,000.00,"},
			"Laptop $880 each\r\n":                                 {"which states $880.00, agreed $800.00,"},
			"50 x Laptop at $880.00 each: $40,000.00\r\n":          {"which states $880.00, agreed $800.00,"},
			"The laptops: USD 44,000.00\r\n":                       {"which states $44,000.00, agreed $40,000.00,"},
		} {
			h := placeDealOffering(t, func(key string) string {
				offer := strings.Replace(offerWithConditions(`{"quantity": "50"}`)(key), `"currency": "USD"`, `"currency": "USD", "price_minor": 80000`, 1)
				return strings.Replace(offer, `"amount_minor": 6000`, `"amount_minor": 4000000`, 1)
			})
			file := paperFile(t, "From: a@kettle.example\r\nSubject: invoice\r\n\r\n"+body)
			if way == "paper" {
				dealRun(t, "check", "--paper", file, "--about-to", "pay", "--deal", h.dealID)
			} else {
				dealRun(t, "note", "--deal", h.dealID, "--kind", "evidence", "--email", file)
			}
			paid := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":4000000,"authorized_max_minor":4000000,"payment_ref":"`+v1LnHash+`"}`))
			require.Equal(t, "pause", paid["verdict"], "%s %q: %v", way, body, paid)
			for _, n := range named {
				assert.Contains(t, paid["card"], n, "%s %q", way, body)
			}
			// The report's row says each amount that differs.
			if strings.Contains(body, "Total: $44,000.00") {
				var row string
				for _, p := range dealRun(t, "report", "--deal", h.dealID)["papers"].([]any) {
					if m := p.(map[string]any); m["kind"] == "paper" || m["kind"] == "email" {
						row += m["say"].(string)
					}
				}
				assert.Contains(t, row, "it states $880.00 where you agreed $800.00", "%s %q", way, body)
				assert.Contains(t, row, "it states $44,000.00 where you agreed $40,000.00", "%s %q", way, body)
			}
		}
	}
}
