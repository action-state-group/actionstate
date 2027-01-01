package deal

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// A payment after a paper that gave no amount to compare is put to the person:
// a picture or a PDF, and a mail with a PDF beside it (actionstate#4515).
func TestAPaymentAfterAPaperWithNoAmountReadAsks(t *testing.T) {
	mail := "From: a@kettle.example\r\nSubject: your order\r\nContent-Type: multipart/mixed; boundary=b\r\n\r\n--b\r\nContent-Type: text/plain\r\n\r\nThank you for your order.\r\n--b\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=\"invoice.pdf\"\r\n\r\n%PDF-1.7 x\r\n--b--\r\n"
	for name, body := range map[string]string{
		"a PDF":              "%PDF-1.7 x",
		"a picture":          "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR",
		"a mail and its PDF": mail,
	} {
		t.Run(name, func(t *testing.T) {
			h := placeDealOffering(t, func(key string) string {
				offer := offerWithConditions(`{"quantity": "50"}`)(key)
				return strings.Replace(strings.Replace(offer, `"currency": "USD"`, `"currency": "USD", "price_minor": 80000`, 1), `"amount_minor": 6000`, `"amount_minor": 4000000`, 1)
			})
			dealRun(t, "check", "--paper", paperFile(t, body), "--about-to", "pay", "--deal", h.dealID)
			paid := dealRun(t, "check", "--deal", h.dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":4000000,"authorized_max_minor":4000000,"payment_ref":"`+v1LnHash+`"}`))
			assert.Equal(t, "pause", paid["verdict"], "%v", paid)
		})
	}
}
