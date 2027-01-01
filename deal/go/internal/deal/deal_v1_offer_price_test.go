package deal

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// The price of an offer is for one piece: the order's total given as that
// price, several pieces, is refused, both figures named.
func TestAnOffersPriceIsForOnePiece(t *testing.T) {
	newV1Side(t)
	offer := func(terms, rows string) []string {
		body := strings.Replace(v1OfferInput, `{"item": "lamp", "currency": "USD"}`, terms, 1)
		body = strings.Replace(body, `"amount_minor": 6000`, `"amount_minor": `+rows, 1)
		return []string{"offer", "--input", writeJSON(t, body), "--out", filepath.Join(t.TempDir(), "offer.json")}
	}
	chairs := func(price string) string {
		return `{"item": "chair", "quantity": 12, "price_minor": ` + price + `, "currency": "USD"}`
	}
	err := v1Err(t, offer(chairs("54000"), "54000")...)
	for _, part := range []string{"price of one piece", "quantity is 12", "$6,480", "owe $540"} {
		assert.Contains(t, err, part)
	}
	past := `{"item": "lamp", "quantity": 1000000, "price_minor": 10000000000000, "currency": "USD"}`
	assert.Contains(t, v1Err(t, offer(past, "10000000000000")...), "more than any amount")
	for name, c := range map[string][2]string{
		"the price of one":            {chairs("4500"), "54000"},
		"tax, delivery and fees":      {chairs("4500"), "58700"},
		"a discount":                  {chairs("4500"), "48600"},
		"no price, the total in rows": {`{"item": "chair", "quantity": 12, "currency": "USD"}`, "54000"},
		"a row that is the deposit":   {`{"item": "chair", "quantity": 12, "price_minor": 4500, "deposit_minor": 4500, "currency": "USD"}`, "4500"},
		"one piece":                   {`{"item": "lamp", "price_minor": 6000, "currency": "USD"}`, "6000"},
	} {
		t.Run(name, func(t *testing.T) { dealRun(t, offer(c[0], c[1])...) })
	}
	t.Run("no total at all", func(t *testing.T) {
		body := strings.Replace(v1OfferInput, `"amount_minor": 6000, "currency": "USD"`, ``, 1)
		body = strings.Replace(body, `{"item": "lamp", "currency": "USD"}`, chairs("4500"), 1)
		dealRun(t, "offer", "--input", writeJSON(t, body), "--out", filepath.Join(t.TempDir(), "offer.json"))
	})
}
