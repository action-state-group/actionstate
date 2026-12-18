package book

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// The approved ceiling is written at its currency's own scale (#1865).
func TestApprovedCeilingIsWrittenAtItsCurrencysScale(t *testing.T) {
	for _, tc := range []struct {
		currency string
		minor    int64
		want     string
	}{
		{"KRW", 1500, "1500 KRW"},
		{"KWD", 1500, "1.500 KWD"},
		{"KWD", 5, "0.005 KWD"},
		{"USD", 1500, "15.00 USD"},
		{"USD", 5, "0.05 USD"},
		{"JPY", 0, "0 JPY"},
		{"usd", 1100, "11.00 USD"},
		{"BTC", 1500, "1500 BTC"},
		{"XYZ", 1500, "15.00 XYZ"},
	} {
		assert.Equal(t, tc.want, minorWords(tc.minor, tc.currency), tc.currency)
	}
}

func TestRecordedLineSaysTheCeilingAtItsScale(t *testing.T) {
	for cur, want := range map[string]string{
		"KRW": "approved ceiling 1500 KRW (a limit, not the charge)",
		"KWD": "approved ceiling 1.500 KWD (a limit, not the charge)",
	} {
		ceiling := int64(1500)
		r := backfillSourceRecord{RecordKind: "spend_approval", ApprovedCeilingMinor: &ceiling, Currency: cur}
		assert.Contains(t, r.recorded(), want)
	}
}
