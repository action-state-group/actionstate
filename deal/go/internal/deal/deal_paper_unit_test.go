// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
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
