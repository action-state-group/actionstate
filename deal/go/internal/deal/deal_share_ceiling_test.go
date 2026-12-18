package deal

import (
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// openCeilingDeal opens a purchase whose opening record holds nothing else
// a shared copy withholds (an HMAC'd domain, a price and a currency), with a
// spending limit of $50.00 above the $48.00 price, or none.
func openCeilingDeal(t *testing.T, limit bool) string {
	t.Helper()
	intent := `{"verbatim": "buy it", "max_total_minor": 5000}`
	if !limit {
		intent = `{"verbatim": "buy it"}`
	}
	dealID := dealRun(t, "open", "--input", writeJSON(t, `{
		"type": "purchase", "channel": "web",
		"intent": `+intent+`,
		"who": {"domain": "shop.example"},
		"terms": {"price_minor": 4800, "currency": "USD"},
		"recourse": {"rail": "card", "refundable": true}
	}`))["deal_id"].(string)
	dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":4800,"authorized_max_minor":4800}`))
	return dealID
}

// The counterparty never learns the user's spending limit; the adjudicator
// may (it is how "over your limit" is judged).
func TestDealSpendingLimitIsPrivateFromTheCounterparty(t *testing.T) {
	dealFixture(t)
	// Without a limit, the counterparty's copy discloses the opening record.
	twin := openCeilingDeal(t, false)
	b, _ := sharedCopy(t, twin, dealprofile.AudienceCounterparty, "x")
	ext := dealReportOf(b)
	require.Equal(t, false, ext["steps"].([]any)[0].(map[string]any)["withheld"])

	dealID := openCeilingDeal(t, true)
	b, raw := sharedCopy(t, dealID, dealprofile.AudienceCounterparty, "x")
	assert.NotContains(t, raw, "max_total_minor")
	assert.NotContains(t, raw, "$50.00")
	assert.NotContains(t, raw, "50.00")
	ext = dealReportOf(b)
	assert.Equal(t, true, ext["steps"].([]any)[0].(map[string]any)["withheld"], "the opening record carries the limit: withheld")
	assert.Contains(t, ext["withheld"], "your spending limit")

	_, raw = sharedCopy(t, dealID, dealprofile.AudienceAdjudicator, "x")
	assert.Contains(t, raw, `"max_total_minor":5000`, "the adjudicator's copy carries the limit")

	// The counterparty's page too.
	html := filepath.Join(t.TempDir(), "c.html")
	dealRun(t, "report", "--deal", dealID, "--html", html, "--share", "counterparty", "--to", "the shop")
	page, err := os.ReadFile(html)
	require.NoError(t, err)
	assert.NotContains(t, string(page), "max_total_minor")
	assert.NotContains(t, string(page), "$50.00")
}

// The gate on its own, as if withholding had missed the limit: a counterparty
// copy naming it, as the field or as money, is refused; the adjudicator's is
// not; and the limit is not refused where it equals the price the seller
// asked.
func TestDealCeilingGate(t *testing.T) {
	events := []sealedEvent{{Event: dealEvent{Kind: "open", Open: &dealOpen{
		Intent: dealIntent{MaxTotalMinor: ptrInt64(5000)},
		Terms:  dealTerms{PriceMinor: ptrInt64(4800), Currency: "USD"},
	}}}}
	for _, page := range []string{`{"intent":{"max_total_minor":5000}}`, "approved $50.00 (your limit)", "approved 50.00 USD"} {
		assert.Error(t, dealCeilingGate([]byte(page), events, dealprofile.AudienceCounterparty), page)
		assert.NoError(t, dealCeilingGate([]byte(page), events, dealprofile.AudienceAdjudicator), page)
	}
	for _, page := range []string{"pay $48.00 on the card rail", "charged $150.00", "$500.00", "at 05:00:00 on 2026-10-03"} {
		assert.NoError(t, dealCeilingGate([]byte(page), events, dealprofile.AudienceCounterparty), page)
	}
	events[0].Event.Open.Terms.PriceMinor = ptrInt64(5000)
	assert.NoError(t, dealCeilingGate([]byte("pay $50.00 on the card rail"), events, dealprofile.AudienceCounterparty), "the limit equals the asked price: the seller knows that amount")
	assert.True(t, strings.HasPrefix(dealBasisYourLimit, "your"))
}

func ptrInt64(v int64) *int64 { return &v }

// openShortMerchantDeal is the shortest merchant deal: open, a passing check
// (snapshot, check, approval) and the merchant's own email: five steps.
func openShortMerchantDeal(t *testing.T) string {
	t.Helper()
	dealID := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"Buy the sticker pack, no more than $50 all in","max_total_minor":5000,"allowed":["pay"]},
		"who":{"name":"Shop Example","domain":"shop.example"},
		"terms":{"item":"sticker pack","quantity":1,"price_minor":4800,"currency":"USD"},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":4800,"authorized_max_minor":4800}`))
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation.eml"))
	return dealID
}

// A shared copy carries the merchant's email as its digests and the
// verification result, never the message: no header, no body, no name. The
// raw .eml stays in the local deal store (`deal verify-email` re-checks it
// there); not even the user's own bundle carries it.
func TestDealSharedMerchantEmailIsDigestAndVerdict(t *testing.T) {
	inBothReportModes(t, dealSharedMerchantEmailIsDigestAndVerdict)
}

func dealSharedMerchantEmailIsDigestAndVerdict(t *testing.T, inLog bool) {
	dealFixture(t)
	stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": merchantKeyTXT(t), dmarcName: merchantDMARC(t)})
	dealID := openShortMerchantDeal(t)
	for i, audience := range []string{dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator} {
		b, raw := sharedCopy(t, dealID, audience, "x")
		if inLog {
			require.Len(t, b["records"], 6+i+1, "the 6 steps (the check's counterparty_profile among them, withheld) and every copy's sealed report so far")
		} else {
			require.Len(t, b["records"], 6, "the 6 steps (the check's counterparty_profile among them, withheld); no copy's report is on the log")
		}
		assert.Contains(t, raw, `"message_digest":"`)
		assert.Contains(t, raw, `"key_records_digest":"`)
		assert.Contains(t, raw, `"dkim":"pass"`)
		for _, v := range []string{"DKIM-Signature", "Received:", "Subject:", "From:", "Content-Type", "Sam Customer", "sam.customer@mail.example", "orders@shop.example"} {
			assert.NotContains(t, raw, v, audience)
		}
	}

	own, err := invoke(t, "", "--profile", "deal", "bundle", "--deal", dealID)
	require.NoError(t, err)
	assert.NotContains(t, own, "DKIM-Signature", "the raw email is in no bundle")
}

// The merchant's charged total is a structured amount, shared even when it
// equals the user's limit: a buyer whose receipt shows a charge at the limit,
// above what the agent paid, can still hand the seller a copy carrying it
// (capsule-cli#278).
func TestAChargeAtTheLimitIsShared(t *testing.T) {
	dealFixture(t)
	stubDNS(t, map[string]string{merchantSelector + "._domainkey.shop.example": merchantKeyTXT(t), dmarcName: merchantDMARC(t)})
	dealID := dealRun(t, "open", "--input", writeJSON(t, `{"type":"purchase","channel":"web",
		"intent":{"verbatim":"Buy the sticker pack","max_total_minor":6400,"allowed":["pay"]},
		"who":{"name":"Shop Example","domain":"shop.example"},
		"terms":{"item":"sticker pack","quantity":1,"price_minor":4800,"currency":"USD"},
		"recourse":{"rail":"card","refundable":true}}`))["deal_id"].(string)
	dealRun(t, "check", "--deal", dealID, "--input", writeJSON(t, `{"action":"pay","amount_minor":4800,"authorized_max_minor":4800}`))
	dealRun(t, "note", "--deal", dealID, "--kind", "evidence", "--email", filepath.Join(merchantFixture, "confirmation.eml"))
	_, raw := sharedCopy(t, dealID, dealprofile.AudienceCounterparty, "x")
	assert.Contains(t, raw, `"charged":"$64.00"`, "the merchant's total at the limit travels")
	assert.NotContains(t, raw, "max_total_minor")
}

// A merchant's charge in another currency is not an amount the copy shows in
// the deal's: its minor units equal to the limit exempt nothing.
func TestAChargeInAnotherCurrencyExemptsNothing(t *testing.T) {
	limit, total := int64(6400), int64(6400)
	open := sealedEvent{Event: dealEvent{Kind: "open", Open: &dealOpen{Intent: dealIntent{MaxTotalMinor: &limit}, Terms: dealTerms{Currency: "USD"}}}}
	charge := func(currency string) sealedEvent {
		return sealedEvent{Event: dealEvent{Kind: "evidence", Evidence: &dealEvidence{Email: &merchantEmail{Parsed: merchantEmailParsed{TotalMinor: &total, Currency: currency}}}}}
	}
	assert.True(t, dealShownAmounts([]sealedEvent{open, charge("USD")})[amountIn("USD", 6400)])
	assert.True(t, dealShownAmounts([]sealedEvent{open, charge("")})[amountIn("USD", 6400)], "an email that names no currency is read in the deal's")
	assert.False(t, dealShownAmounts([]sealedEvent{open, charge("JPY")})[amountIn("USD", 6400)])
	assert.ErrorContains(t, dealCeilingGate([]byte("my max is $64.00"), []sealedEvent{open, charge("JPY")}, dealprofile.AudienceCounterparty), "your spending limit")
}

func ceilingEvents(limit int64) []sealedEvent {
	return []sealedEvent{{Event: dealEvent{Kind: "open", Open: &dealOpen{
		Intent: dealIntent{PartyRole: dealRoleBuyer, MaxTotalMinor: &limit},
		Terms:  dealTerms{Currency: "USD"}}}}}
}

// A bound of a currency without two decimals is refused in the form it is
// said in, grouped or not, and a different amount that ends in the same digits
// passes (evidencebook#1862).
func TestTheCeilingGateRefusesASpokenBound(t *testing.T) {
	gate := func(currency string, limit int64, text string) error {
		events := ceilingEvents(limit)
		events[0].Event.Open.Terms.Currency = currency
		return dealCeilingGate([]byte(text), events, dealprofile.AudienceCounterparty)
	}
	for _, c := range []struct {
		currency string
		limit    int64
		refused  []string
		passes   []string
	}{
		{"KRW", 1500, []string{"1,500 KRW", "1500 KRW", "up to 1,500 KRW."}, []string{"11,500 KRW", "1,500,000 KRW", "1.1500 KRW"}},
		{"KRW", 500, []string{"500 KRW"}, []string{"1,500 KRW", "2.500 KRW"}},
		{"KWD", 1500, []string{"1.500 KWD"}, []string{"11.500 KWD"}},
		{"USD", 500, []string{"$5"}, []string{"$5.50", "$15", "$5k"}},
		{"KRW", 1, []string{"1 KRW"}, []string{"1,500 KRW"}},
		{"KRW", 1500, []string{"lowest I'll take is 1500", "KRW 1500"}, []string{"lowest I'll take is 1600"}},
		{"KWD", 1500, []string{"max KWD 1.5", "1.500 KWD"}, []string{"max KWD 1.6"}},
		{"BTC", 1500, []string{"1500 msat"}, []string{"1600 msat"}},
		{"CLF", 1500, []string{"CLF 0.1500"}, []string{"CLF 0.1600"}},
	} {
		for _, text := range c.refused {
			assert.ErrorContains(t, gate(c.currency, c.limit, text), "your spending limit", "%s %d %q", c.currency, c.limit, text)
		}
		for _, text := range c.passes {
			assert.NoError(t, gate(c.currency, c.limit, text), "%s %d %q", c.currency, c.limit, text)
		}
	}
}

// An amount in another currency exempts no bound of the deal's: a $15.00
// payment does not make a 1,500 KRW floor public (evidencebook#1863).
func TestAnAmountInAnotherCurrencyExemptsNoBound(t *testing.T) {
	limit, paid := int64(1500), int64(1500)
	events := ceilingEvents(limit)
	events[0].Event.Open.Terms.Currency = "KRW"
	act := func(currency string) []sealedEvent {
		return append(slices.Clone(events), sealedEvent{Event: dealEvent{Kind: "act", Act: &dealAct{Action: "pay", AmountMinor: &paid, Currency: currency}}})
	}
	assert.True(t, dealShownAmounts(act("KRW"))[amountIn("KRW", 1500)])
	assert.False(t, dealShownAmounts(act("USD"))[amountIn("KRW", 1500)])
	assert.ErrorContains(t, dealCeilingGate([]byte("max 1500 KRW"), act("USD"), dealprofile.AudienceCounterparty), "your spending limit")
}

// A random id in base64url (the COSE checkpoint, a witness) is not prose:
// with a limit of 8.00, "8krsil…" read as 8 kr and "8gbp-…" as 8 GBP, and a
// counterparty copy was refused at random (issue #26). The fixed tokens are
// rows of TestTheGateMasksOnlyACoseValueInRealJSON; here they are drawn at
// random with a fixed seed, so a failure names its token; each starts with
// the limit's digit, the shape that was refused.
func TestRandomBase64urlIdsNeverStateTheLimit(t *testing.T) {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	events := ceilingEvents(800)
	r := rand.New(rand.NewSource(26))
	for range raceRounds(20000) {
		tok := make([]byte, 43)
		for i := range tok {
			tok[i] = alphabet[r.Intn(len(alphabet))]
		}
		tok[0] = '8'
		require.NoError(t, dealCeilingGate([]byte(`{"cose":"`+string(tok)+`"}`), events, dealprofile.AudienceCounterparty), string(tok))
	}
}
