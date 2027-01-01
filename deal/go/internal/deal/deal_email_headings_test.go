package deal

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// No heading of the emailed receipt calls a sender "the merchant": the shop's
// own signed email, another domain's and one with no signature (#3568).
func TestNoEmailHeadingSaysMerchant(t *testing.T) {
	signed, err := os.ReadFile(filepath.Join(merchantFixture, "confirmation.eml"))
	require.NoError(t, err)
	// The same message with its signature header, and that header's folded lines, left out.
	var kept []string
	in := false
	for _, line := range strings.SplitAfter(string(signed), "\n") {
		folded := strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t")
		in = strings.HasPrefix(strings.ToLower(line), "dkim-signature:") || in && folded
		if !in {
			kept = append(kept, line)
		}
	}
	unsigned := filepath.Join(t.TempDir(), "unsigned.eml")
	require.NoError(t, os.WriteFile(unsigned, []byte(strings.Join(kept, "")), 0o600))

	headings := regexp.MustCompile(`(?s)<h2[^>]*>.*?</h2>|<th[^>]*>.*?</th>|<p style="margin:0 0 4px;font-weight:600;">.*?</p>|DKIM signature|Email signature`)
	for _, tc := range []struct{ name, who, email string }{
		{"the shop's own domain", `{"name": "Shop", "domain": "shop.example"}`, filepath.Join(merchantFixture, "confirmation.eml")},
		{"another domain", `{"name": "Kettle", "domain": "kettle.example"}`, filepath.Join(merchantFixture, "confirmation.eml")},
		{"no signature", `{"name": "Shop", "domain": "shop.example"}`, unsigned},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dealFixture(t)
			setDealClock(t, "2026-10-03T21:00:00Z")
			stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": merchantKeyTXT(t), dmarcName: merchantDMARC(t)})
			id := dealRun(t, "open", "--input", writeJSON(t, `{"type": "purchase", "channel": "web",
				"intent": {"verbatim": "Buy stickers, no more than $100", "max_total_minor": 10000, "allowed": ["pay"]},
				"who": `+tc.who+`,
				"terms": {"item": "sticker pack", "quantity": 1, "price_minor": 6400, "currency": "USD"},
				"recourse": {"rail": "card", "refundable": true}}`))["deal_id"].(string)
			dealRun(t, "note", "--deal", id, "--kind", "evidence", "--email", tc.email)
			require.Equal(t, "ticked", dealRun(t, "tick", "--now")["state"])
			mail := dealRun(t, "report", "--deal", id, "--email", filepath.Join(t.TempDir(), "r.eml"))["email"].(map[string]any)
			found := headings.FindAllString(mail["html"].(string), -1)
			assert.Contains(t, strings.Join(found, "\n"), "Emails kept with this receipt")
			for _, h := range found {
				assert.NotContains(t, strings.ToLower(h), "merchant")
			}
			assert.Contains(t, mail["text"], "Emails kept with this receipt")
		})
	}
}
