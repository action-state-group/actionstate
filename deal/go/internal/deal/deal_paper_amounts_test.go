package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Like is compared with like: 7 lamps at 13.00 before tax, 98.28 to pay.
// An amount whose kind the words do not say is never called different.
func TestAnAmountIsComparedWithItsOwnKind(t *testing.T) {
	unit := int64(1300)
	for text, want := range map[string]struct {
		equal                  bool
		total, perUnit, unsure int
	}{
		"Total: $98.28":                           {equal: true},
		"Order total $98.28\n$13.00 each":         {equal: true},
		"Unit price: USD 13.00\nTotal $98.28":     {equal: true},
		"7 x lamp @ $13.00\nAmount due $98.28":    {equal: true},
		"Total: $91.00":                           {total: 1},
		"You paid $105.56":                        {total: 1},
		"$14.00 each\nTotal: $98.28":              {equal: true, perUnit: 1},
		"Subtotal: $91.00\nTax: $7.28":            {unsure: 2},
		"Total tax $7.28":                         {unsure: 1},
		"Lamp $91.00":                             {unsure: 1},
		"Lamp $13.00\nTotal $98.28":               {equal: true},
		"Total: $98.28\nShipping insurance $4.15": {equal: true, unsure: 1},
	} {
		read := paperAmounts(text, 9828, &unit, "USD", "")
		assert.Equal(t, want.equal, read.equal, text)
		assert.Len(t, read.wrongTotal, want.total, text)
		assert.Len(t, read.wrongUnit, want.perUnit, text)
		assert.Len(t, read.unsure, want.unsure, text)
	}
}
