package deal

import (
	"encoding/json"
	"math"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

// orderTotal is what price_minor comes to for the whole order: price times
// quantity, a quantity that is not stated counting as 1. nil when no price is
// stated. ok is false for a quantity below one unit, or a product no amount can
// hold; total is then the largest amount, over any limit.
func orderTotal(price *int64, quantity int64) (total *int64, ok bool) {
	if price == nil {
		return nil, quantity >= 0
	}
	n := max(quantity, 1)
	if quantity < 0 || *price > math.MaxInt64/n {
		most := int64(math.MaxInt64)
		return &most, false
	}
	product := *price * n
	return &product, true
}

// statedQuantity is a record's quantity, 0 when it states none.
func statedQuantity(q *int64) int64 {
	if q == nil {
		return 0
	}
	return *q
}

// checkStatedQuantity refuses a checkout input that states a quantity below
// one: decoded, a 0 reads as unstated and would take the leg's quantity.
func checkStatedQuantity(raw []byte) error {
	var in struct {
		Terms *struct {
			Quantity *int64 `json:"quantity"`
		} `json:"terms"`
	}
	if json.Unmarshal(raw, &in) != nil || in.Terms == nil || in.Terms.Quantity == nil || *in.Terms.Quantity > 0 {
		return nil
	}
	return cli.InputError("--input states a quantity below one (terms.quantity): state how many are bought, or leave it out")
}
