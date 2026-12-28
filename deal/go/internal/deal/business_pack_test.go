package deal

import (
	"testing"

	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
)

// The money line states the quantity and unit price when more than one is
// bought, and claims no breakdown it cannot derive (actionstate#3854).
func TestMoneyLineBreaksDownByQuantity(t *testing.T) {
	w, _ := evidencecli.ActiveWording(evidencecli.Profile{})
	money := func(m int64) string { return formatMoney(m, "USD") }
	unit := int64(80000)
	line := func(quantity, amount int64, price *int64, authorized *int64) string {
		snap := dealSnapshot{Action: "pay", AmountMinor: &amount, AuthorizedMaxMinor: authorized}
		return cardFactsLine(w, dealState{}, snap, dealCheckResult{}, dealTerms{Quantity: quantity, PriceMinor: price}, money, money, true, true, nil)
	}
	upTo := int64(4500000)

	assert.Equal(t, money(80000), line(1, 80000, &unit, nil))
	assert.Equal(t, money(80000)+" + "+money(3000)+" tax and fees", line(1, 83000, &unit, nil))
	assert.Equal(t, "50 × "+money(80000)+" = "+money(4000000), line(50, 4000000, &unit, nil))
	assert.Equal(t, "50 × "+money(80000)+" + "+money(330000)+" tax and fees = "+money(4330000), line(50, 4330000, &unit, nil))
	assert.Equal(t, "50 × "+money(80000)+" = "+money(4000000)+", up to "+money(upTo), line(50, 4000000, &unit, &upTo))
	// No quantity, no price, or a price that is not one unit's: the total only.
	assert.Equal(t, money(4330000), line(0, 4330000, &unit, nil))
	assert.Equal(t, money(4330000), line(50, 4330000, nil, nil))
	total := int64(4000000)
	assert.Equal(t, money(4330000), line(50, 4330000, &total, nil))
}
