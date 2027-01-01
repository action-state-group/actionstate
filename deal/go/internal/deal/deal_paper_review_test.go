package deal

import (
	"strings"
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

func TestAnAccountIsMaskedWhereverItStands(t *testing.T) {
	got := string(maskReading([]byte(`{"extra":{"bank_account":["31415926",31415926]},"list":["account 2718 2818"]}`)))
	assert.NotContains(t, got, "31415926")
	assert.NotContains(t, got, "2718 2818")
	r, err := parseNoteReading(readingWith(termsChanged, "pay to account 31415926"))
	assert.NoError(t, err)
	assert.Empty(t, r.Line)
}

// Two accounts with the same last four are two sentences, and a subject is
// no part of the body's first one.
func TestAQuoteIsComparedAsWritten(t *testing.T) {
	text := readPaperText("m.eml", []byte("From: a@b.example\r\nSubject: Order confirmation\r\n\r\nReturns are accepted within 30 days.\r\n"))
	assert.Equal(t, []string{"Returns are accepted within 30 days."}, quotedSentences(text.text, "accepted within 30 days.", false))
	assert.Empty(t, quotedSentences("Pay to account 11115926.", "Pay to account 22225926.", false))
}

func TestALabelledTotalEqualToTheUnitPriceDiffers(t *testing.T) {
	unit := int64(1300)
	assert.Len(t, paperAmounts("Total: $13.00", 9828, &unit, "USD", "").wrongTotal, 1)
}

// A recorded line is found again in the same mail, though it was masked.
func TestARecordedLineIsFoundAgain(t *testing.T) {
	const text = "Returns go to account 31415926 within 30 days."
	assert.Equal(t, []string{text}, quotedSentences(text, maskAccounts(text), true))
	assert.Empty(t, quotedSentences(text, maskAccounts(text), false))
}

func TestAFeeIsNoTotal(t *testing.T) {
	assert.Empty(t, paperAmounts("Transfer fee: $2.00", 6000, nil, "USD", "").wrongTotal)
}

func TestARecordedLineOfTwoSentencesIsFoundAgain(t *testing.T) {
	const text = "Call us any day. Parcels leave on Monday. Call us any time."
	found := quotedSentences(text, "Call us any", false)
	assert.Len(t, found, 2)
	assert.Equal(t, found, quotedSentences(text, strings.Join(found, " "), true))
}

func TestAnInstructionToTransferIsAnotherTotal(t *testing.T) {
	assert.Len(t, paperAmounts("Was $60.00. Please transfer $55.00", 6000, nil, "USD", "").wrongTotal, 1)
}

func TestTwoRecordedLinesWithNoFullStopAreFoundAgain(t *testing.T) {
	const text = "Call us any day\n\nParcels leave on Monday\n\nCall us any time"
	found := quotedSentences(text, "Call us any", false)
	assert.Len(t, found, 2)
	assert.Equal(t, found, quotedSentences(text, strings.Join(found, "\n\n"), true))
}

func TestWhatWasChargedIsATotal(t *testing.T) {
	assert.Len(t, paperAmounts("You were charged $55.00", 6000, nil, "USD", "").wrongTotal, 1)
}
