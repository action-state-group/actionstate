package deal

import (
	"slices"
	"testing"
)

func FuzzMoneyAmounts(f *testing.F) {
	type seed struct {
		text   string
		decIdx uint8
	}
	seeds := []seed{
		{"$1,700.00", 1},
		{"1.700,00 €", 1},
		{"USD 1 700", 1},
		{"1.7k dollars", 1},
		{"lowest I'll take is 1700", 1},
		{"1.5 sat", 0},
		{"8aed04c2", 1},
		{".123", 1},
		{"7,000 000,000 USD", 1},
		{"99999999999999999999999999 USD", 1},
		{"", 0},
	}
	for _, s := range seeds {
		f.Add(s.text, s.decIdx)
	}
	decimalsTable := [4]int{0, 2, 3, 6}
	f.Fuzz(func(t *testing.T, text string, decIdx uint8) {
		dec := decimalsTable[decIdx%4]
		a1 := moneyAmounts(text, dec)
		a2 := moneyAmounts(text, dec)
		if !slices.Equal(a1, a2) {
			t.Fatalf("nondeterministic moneyAmounts: %v vs %v", a1, a2)
		}
		for _, v := range a1 {
			if v < 0 {
				t.Fatalf("negative amount %d for text=%q dec=%d", v, text, dec)
			}
		}
	})
}
