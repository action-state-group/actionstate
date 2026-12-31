package deal

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// A kept reading states an account by its last four only, wherever it is.
func TestAKeptReadingHoldsNoWholeAccount(t *testing.T) {
	got := string(maskReading([]byte(`{"bank_account":"31415926","words":"pay to account 31415926","amount":"$4.00","quantity":2}`)))
	assert.NotContains(t, got, "31415926")
	assert.Contains(t, got, "ending 5926")
	assert.Contains(t, got, `"quantity":2`)
}

func TestThreeDecimalsAreAFraction(t *testing.T) {
	for figure, want := range map[string]int64{"1.234": 1234, "1,234.567": 1234567, "1,234": 1234000} {
		n, ok := figureMinor(figure, 3)
		assert.True(t, ok, figure)
		assert.Equal(t, want, n, figure)
	}
	n, _ := figureMinor("1.234", 2)
	assert.Equal(t, int64(123400), n)
}

// A larger amount beside the agreed total is no part of it.
func TestALargerAmountBesideTheTotalIsSeen(t *testing.T) {
	assert.True(t, paperAmounts("Was $60.00. Now pay $66.00", 6000, nil, "USD", "").over)
	assert.False(t, paperAmounts("Subtotal: $66.00\nTotal: $60.00", 6000, nil, "USD", "").over)
}

// A paper record changed beside its step is told apart.
func TestAPaperRecordIsAsItsStepSays(t *testing.T) {
	arrived := &dealEvidence{About: "paper ", Detail: paperArrived, Paper: &dealPaper{Answer: paperArrived, Open: []string{"bank_account", "amount"}}}
	assert.True(t, paperSealedAs(arrived))
	arrived.Paper.Open = nil
	assert.False(t, paperSealedAs(arrived))
	assert.False(t, paperSealedAs(&dealEvidence{Detail: "nothing_found_that_differs", Paper: &dealPaper{}}))
}
