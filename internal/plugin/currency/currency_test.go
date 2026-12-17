package currency_test

import (
	"testing"

	"github.com/action-state-group/evidencebook/internal/plugin/currency"
	"github.com/stretchr/testify/assert"
)

func TestMinorUnits(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		code  string
		scale int
		ok    bool
	}{
		{"USD", 2, true},
		{"BGN", 2, true},
		{"JPY", 0, true},
		{"KWD", 3, true},
		{"CLF", 4, true},
		{"XAU", 0, false},
		{"", 0, false},
		{"US", 0, false},
		{"USD AED", 0, false},
		{"usd", 0, false},
	} {
		scale, ok := currency.MinorUnits(c.code)
		assert.Equal(t, c.scale, scale, "code %q", c.code)
		assert.Equal(t, c.ok, ok, "code %q", c.code)
	}
}
