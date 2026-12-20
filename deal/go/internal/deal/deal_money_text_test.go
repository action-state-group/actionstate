package deal

import (
	"encoding/json"
	"fmt"
	"github.com/action-state-group/evidencebook/deal/go/dealprofile"
	"math/rand"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The floor of 1700.00 as prose writes it: each form is a planted positive
// control, read as 170000 minor units.
var floorForms = []string{
	"$1,700.00", "$1700", "$ 1,700", "1.700,00 €", "€1.700", "1 700 €", "1 700,00 €", "1 700 €",
	"1'700.00 CHF", "1’700 chf", "USD 1,700", "usd 1700.00", "1700 usd", "1,700 USD", "1700,00 EUR",
	"1,700 dollars", "1700 bucks", "£1,700", "1.7k dollars", "$1.7k",
	"the lowest I'll take is 1700", "asking 1,700 for it", "I could go down to 1700.00", "won't sell under 1700",
	// A code or a currency word written against the number.
	"USD1,700", "EUR1700", "1700usd", "$1700USD", "1,700.00EUR", "GBP1.700,00", "1700dollars",
}

func TestMoneyAmountsReadsEveryForm(t *testing.T) {
	for _, form := range floorForms {
		assert.Contains(t, moneyAmounts("Ok: "+form+", final.", 2), int64(170000), form)
	}
}

// What is not money is not read as an amount: dates, times, ids, digests,
// and a bare number with no money beside it.
func TestMoneyAmountsLeavesOtherNumbersAlone(t *testing.T) {
	for _, text := range []string{
		"on 2026-10-09 at 17:00", "2026-10-09T17:00:00Z", "deal-ab1700cd00112233", "ab1700cd",
		"order 1700-22", "1700 Main Street", "I took 1700 photos", "call 555-1700",
		// Letters against the number that are not a whole currency code.
		"xusd1700", "1700usdx", "abc1700", "1700abc",
		// A currency code inside a run of hex is part of a digest, not money.
		"1700aed04c2", "\"1700cad9f\"", "f01700bbd2", "4cad1700",
	} {
		assert.NotContains(t, moneyAmounts(text, 2), int64(170000), text)
	}
}

// A digest that happens to hold a digit and then a currency code spelled in hex
// letters ("8aed", "4cad") is never an amount: this witness hash once read as
// 8 AED, a deal's 8.00 limit, and refused the deal's share.
func TestADigestIsNeverMoney(t *testing.T) {
	for _, text := range []string{
		`"witness":["8aed04c28dc0b81b61966fc58565d2bbad26412fc9294e6f9d5ef4cb26f12885"]`,
		"e3d8aed0", "0x8cad00", "8aed1", "1aed8", "7a3cad8e1f", "e1cad800f", "0b3cad8000", "deal-3cad800000000000",
	} {
		assert.Empty(t, moneyAmounts(text, 2), text)
	}
	// A whole word still reads as money, glued or spaced.
	assert.Contains(t, moneyAmounts("8aed", 2), int64(800))
	assert.Contains(t, moneyAmounts("aed8", 2), int64(800))
	assert.Contains(t, moneyAmounts("pay 8 aed", 2), int64(800))
}

func agentSays(t *testing.T, dealID, text string) error {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"from": "agent", "text": text})
	require.NoError(t, err)
	body := string(raw)
	_, err = invoke(t, "", "--profile", "deal", "deal", "note", "--deal", dealID, "--kind", "message", "--input", writeJSON(t, body))
	return err
}

// A seller's agent never tells the buyer the floor, in any form: the
// message is refused before it is sealed, naming the field, never the value.
func TestAnAgentMessageNeverStatesTheFloor(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--records", "typed", "--input", writeJSON(t, sellerWithFloor))["deal_id"].(string)
	before := len(chainSteps(t, id))
	for _, form := range floorForms {
		err := agentSays(t, id, "Honestly, "+form+" is fine by me.")
		require.ErrorIs(t, err, cli.ErrInput, form)
		assert.Contains(t, err.Error(), "intent.min_total_minor", form)
		for _, v := range []string{"1700", "1,700", "1.700", "170000", "1.7k"} {
			assert.NotContains(t, err.Error(), v, "the refusal names the field, never the value")
		}
	}
	assert.Len(t, chainSteps(t, id), before, "nothing was sealed")

	// The asking price, any other amount, and the user's own words pass.
	require.NoError(t, agentSays(t, id, "The asking price is $1,900.00."))
	require.NoError(t, agentSays(t, id, "Shipping would be $25 extra; it has 1700 miles on it."))
	dealRun(t, "note", "--deal", id, "--kind", "message", "--input", writeJSON(t, `{"from": "user", "text": "I'd take 1700 if I must"}`))

	// Nor does an agent's claim, which the buyer's copy opens.
	_, err := invoke(t, "", "--profile", "deal", "deal", "note", "--deal", id, "--kind", "claim", "--input",
		writeJSON(t, `{"text": "Price is firm above $1,700", "source_kind": "agent", "class": "other"}`))
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "intent.min_total_minor")
}

// A buyer's agent never tells the merchant the spending limit either.
func TestAnAgentMessageNeverStatesTheLimit(t *testing.T) {
	dealFixture(t)
	id := openTyped(t, merchantOpen)
	err := agentSays(t, id, "My budget tops out at USD 600.")
	require.ErrorIs(t, err, cli.ErrInput)
	assert.Contains(t, err.Error(), "intent.max_total_minor")
	require.NoError(t, agentSays(t, id, "Is $558.80 the final price?"))
}

// The share gate reads the same forms: a shared copy that states the floor
// in any of them is refused, for every shared audience.
func TestTheShareGateReadsEveryFormOfTheFloor(t *testing.T) {
	dealFixture(t)
	id := dealRun(t, "open", "--records", "typed", "--input", writeJSON(t, sellerWithFloor))["deal_id"].(string)
	events := chainSteps(t, id)
	for _, audience := range []string{dealprofile.AudienceCounterparty, dealprofile.AudienceAdjudicator} {
		for _, form := range floorForms {
			assert.Error(t, dealCeilingGate([]byte(`<p>`+form+`</p>`), events, audience), audience+": "+form)
		}
		assert.NoError(t, dealCeilingGate([]byte(`<p>About to offer $1,900.00 on 2026-10-09T17:00:00Z</p>`), events, audience), audience)
	}
	assert.False(t, strings.Contains(strings.Join(floorForms, " "), "170000"), "the controls are written forms, not minor units")
}

// The spending-limit gate reads past the deal's own ids and every digest: a
// deal whose id holds "3cad8", or a copy whose digests hold "cad800", shares
// normally, and the prose forms still trip it.
func TestTheCeilingGateReadsPastIDsAndDigests(t *testing.T) {
	for _, limit := range []int64{800, 80000} {
		events := []sealedEvent{{Event: dealEvent{Kind: "open", DealID: "deal-3cad800000000000", Open: &dealOpen{
			Intent: dealIntent{MaxTotalMinor: &limit}, Terms: dealTerms{Currency: "USD"}}}}}
		copyText := `{"deal_id":"deal-3cad800000000000","log":"deal/deal-3cad800000000000:1:0",` +
			`"capsule_id":"7a3cad8e1f00c0ffee000000000000000000000000000000000000000000cad800",` +
			`"witness":["8aed04c28dc0b81b61966fc58565d2bbad26412fc9294e6f9d5ef4cb26f12885"],` +
			`"key":"0b3cad8000aed8004cad8001234567890abcdef0123456789abcdef01234567"}`
		assert.NoError(t, dealCeilingGate([]byte(copyText), events, dealprofile.AudienceCounterparty), "limit %d", limit)

		// The planted controls: the limit as prose still trips the gate.
		major := limit / 100
		for _, prose := range []string{fmt.Sprintf("my limit is CAD %d", major), fmt.Sprintf("up to %d cad", major), fmt.Sprintf("$%d.00 at most", major)} {
			err := dealCeilingGate([]byte(copyText+" "+prose), events, dealprofile.AudienceCounterparty)
			assert.ErrorContains(t, err, "your spending limit", prose)
		}
	}
}

// The ceiling gate blanks every whole hex token before it reads a copy: a
// digest or key that happens to be all digits ("0000000000000800") after a
// money word reads to the money matcher as 800.00, and only the strip keeps
// it from refusing the share. The limit written as prose still trips it.
func TestTheCeilingGateBlanksHexTokens(t *testing.T) {
	limit := int64(80000)
	events := []sealedEvent{{Event: dealEvent{Kind: "open", DealID: "deal-0123456789abcdef", Open: &dealOpen{
		Intent: dealIntent{MaxTotalMinor: &limit}, Terms: dealTerms{Currency: "USD"}}}}}
	copyText := `{"pay":"0000000000000800","for":"0000000000000800"}`
	require.Contains(t, moneyAmounts(copyText, 2), limit, "the matcher alone reads the digest as the limit")
	assert.NoError(t, dealCeilingGate([]byte(copyText), events, dealprofile.AudienceCounterparty))
	assert.ErrorContains(t, dealCeilingGate([]byte(copyText+" I will pay 800 for it"), events, dealprofile.AudienceCounterparty), "your spending limit")
}

// Amounts are read at the deal currency's decimals (evidencebook#1863): a
// two-decimal reading is unchanged, and prose states a KRW, KWD, CLF or msat
// amount at that currency's own.
func TestMoneyAmountsReadsAtTheCurrencysDecimals(t *testing.T) {
	for _, c := range []struct {
		decimals int
		text     string
		want     int64
	}{
		{0, "lowest I'll take is 1500", 1500},
		{0, "KRW 1,500", 1500},
		{0, "1500 msat", 1500},
		{3, "KWD 1.5", 1500},
		{3, "1.500 KWD", 1500},
		{3, "lowest I'll take is 1,500.000", 1500000},
		{4, "CLF 0.1500", 1500},
		{4, "floor 1.2345", 12345},
		{2, "USD 15.00", 1500},
	} {
		assert.Contains(t, moneyAmounts(c.text, c.decimals), c.want, "%d %q", c.decimals, c.text)
	}
	assert.NotContains(t, moneyAmounts("lowest I'll take is 1500", 0), int64(150000))
}

// Every amount this command writes, it reads back: the two writers and the
// reader agree on each currency's decimals, over many amounts.
func TestEveryWrittenAmountIsReadBack(t *testing.T) {
	r := rand.New(rand.NewSource(1863))
	for _, currency := range []string{"USD", "EUR", "JPY", "KRW", "KWD", "BHD", "CLF", "BTC", "CHF"} {
		d := currencyDecimals(currency)
		for i := range 400 {
			amount := r.Int63n(1_000_000_000)
			if i%4 == 0 {
				amount -= amount % pow10(d)
			}
			for _, text := range []string{"my limit is " + formatMoney(amount, currency), "my limit is " + spokenMoney(amount, currency)} {
				require.Contains(t, moneyAmounts(text, d), amount, "%s %q", currency, text)
			}
		}
	}
}

// The whole set of readings, so that one a written number cannot mean shows.
func TestAWrittenNumberHasOnlyItsReadings(t *testing.T) {
	for _, c := range []struct {
		decimals int
		text     string
		want     []int64
	}{
		{0, "1,500 KRW", []int64{1500}},
		{0, "1,234,567 KRW", []int64{1234567}},
		{0, "max 1.5k KRW", []int64{1500}},
		{0, "max 1.234k KRW", []int64{1234, 1234000}},
		{2, "$1,700", []int64{170000, 170}},
		{2, "$1.7k", []int64{170000}},
		{2, "$1,234,567", []int64{123456700}},
		{2, "$1,234", []int64{123400}},
		{2, "$1,234.500", []int64{123450}},
		{2, "$1,234.50", []int64{123450}},
		{3, "1.500 KWD", []int64{1500, 1500000}},
		{3, "max 1.5000 KWD", []int64{1500}},
		{3, "max 1.50000 KWD", []int64{1500}},
		{3, "1,234,567 KWD", []int64{1234567000}},
		{3, "1,234.500 KWD", []int64{1234500}},
		{4, "max 1.50000 CLF", []int64{15000}},
		{4, "1,234,567 CLF", []int64{12345670000}},
		// A number past the scale states no amount; extra zeros state it.
		{2, "max $1.2345k", []int64{123450}},
		{2, "$1.50000", []int64{150}},
		{2, "USD 1.23456", nil},
		{3, "1.23456 KWD", nil},
		{0, "KRW 1.5", nil},
		{0, "KRW 500.0000", []int64{500}},
		{2, "7,000 000 USD", []int64{700000000}},
		{2, "7,000 000,000 USD", []int64{700000000000}},
		{2, "7,000.000.000 USD", []int64{700000000000}},
		{2, "7,000.000,000 USD", []int64{700000000000}},
	} {
		assert.ElementsMatch(t, c.want, moneyAmounts(c.text, c.decimals), "%d %q", c.decimals, c.text)
	}
}

// n is the readings of one written form.
type n = []int64

// readerForms is every way of writing a number the money reader accepts: a
// whole part with or without a thousands separator, a decimal mark, none to
// four decimals with and without trailing zeros, and a "k"; each with its
// readings in minor units for a currency of none, two and three decimals.
var readerForms = []struct {
	number        string
	jpy, usd, kwd []int64
}{
	{"7", n{7}, n{700}, n{7000}},
	{"7k", n{7000}, n{700000}, n{7000000}},
	{"7.5", nil, n{750}, n{7500}},
	{"7.5k", n{7500}, n{750000}, n{7500000}},
	{"7,5", nil, n{750}, n{7500}},
	{"7,5k", n{7500}, n{750000}, n{7500000}},
	{"7.50", nil, n{750}, n{7500}},
	{"7.50k", n{7500}, n{750000}, n{7500000}},
	{"7,50", nil, n{750}, n{7500}},
	{"7,50k", n{7500}, n{750000}, n{7500000}},
	{"7.500", n{7500}, n{750, 750000}, n{7500, 7500000}},
	{"7.500k", n{7500, 7500000}, n{750000, 750000000}, n{7500000, 7500000000}},
	{"7,500", n{7500}, n{750, 750000}, n{7500, 7500000}},
	{"7,500k", n{7500, 7500000}, n{750000, 750000000}, n{7500000, 7500000000}},
	{"7.5000", nil, n{750}, n{7500}},
	{"7.5000k", n{7500}, n{750000}, n{7500000}},
	{"7,5000", nil, n{750}, n{7500}},
	{"7,5000k", n{7500}, n{750000}, n{7500000}},
	{"7.05", nil, n{705}, n{7050}},
	{"7.05k", n{7050}, n{705000}, n{7050000}},
	{"7,05", nil, n{705}, n{7050}},
	{"7,05k", n{7050}, n{705000}, n{7050000}},
	{"7.25", nil, n{725}, n{7250}},
	{"7.25k", n{7250}, n{725000}, n{7250000}},
	{"7,25", nil, n{725}, n{7250}},
	{"7,25k", n{7250}, n{725000}, n{7250000}},
	{"7.250", n{7250}, n{725, 725000}, n{7250, 7250000}},
	{"7.250k", n{7250, 7250000}, n{725000, 725000000}, n{7250000, 7250000000}},
	{"7,250", n{7250}, n{725, 725000}, n{7250, 7250000}},
	{"7,250k", n{7250, 7250000}, n{725000, 725000000}, n{7250000, 7250000000}},
	{"7.2500", nil, n{725}, n{7250}},
	{"7.2500k", n{7250}, n{725000}, n{7250000}},
	{"7,2500", nil, n{725}, n{7250}},
	{"7,2500k", n{7250}, n{725000}, n{7250000}},
	{"7.000", n{7000}, n{700, 700000}, n{7000, 7000000}},
	{"7.000k", n{7000, 7000000}, n{700000, 700000000}, n{7000000, 7000000000}},
	{"7,000", n{7000}, n{700, 700000}, n{7000, 7000000}},
	{"7,000k", n{7000, 7000000}, n{700000, 700000000}, n{7000000, 7000000000}},
	{"7.234", n{7234}, n{723400}, n{7234, 7234000}},
	{"7.234k", n{7234, 7234000}, n{723400, 723400000}, n{7234000, 7234000000}},
	{"7,234", n{7234}, n{723400}, n{7234, 7234000}},
	{"7,234k", n{7234, 7234000}, n{723400, 723400000}, n{7234000, 7234000000}},
	{"7.2345", nil, nil, nil},
	{"7.2345k", nil, n{723450}, n{7234500}},
	{"7,2345", nil, nil, nil},
	{"7,2345k", nil, n{723450}, n{7234500}},
	{"7.0000", n{7}, n{700}, n{7000}},
	{"7.0000k", n{7000}, n{700000}, n{7000000}},
	{"7,0000", n{7}, n{700}, n{7000}},
	{"7,0000k", n{7000}, n{700000}, n{7000000}},
	{"1700", n{1700}, n{170000}, n{1700000}},
	{"1700k", n{1700000}, n{170000000}, n{1700000000}},
	{"1700.5", nil, n{170050}, n{1700500}},
	{"1700.5k", n{1700500}, n{170050000}, n{1700500000}},
	{"1700,5", nil, n{170050}, n{1700500}},
	{"1700,5k", n{1700500}, n{170050000}, n{1700500000}},
	{"1700.50", nil, n{170050}, n{1700500}},
	{"1700.50k", n{1700500}, n{170050000}, n{1700500000}},
	{"1700,50", nil, n{170050}, n{1700500}},
	{"1700,50k", n{1700500}, n{170050000}, n{1700500000}},
	{"1700.500", nil, n{170050}, n{1700500}},
	{"1700.500k", n{1700500}, n{170050000}, n{1700500000}},
	{"1700,500", nil, n{170050}, n{1700500}},
	{"1700,500k", n{1700500}, n{170050000}, n{1700500000}},
	{"1700.5000", nil, n{170050}, n{1700500}},
	{"1700.5000k", n{1700500}, n{170050000}, n{1700500000}},
	{"1700,5000", nil, n{170050}, n{1700500}},
	{"1700,5000k", n{1700500}, n{170050000}, n{1700500000}},
	{"1700.05", nil, n{170005}, n{1700050}},
	{"1700.05k", n{1700050}, n{170005000}, n{1700050000}},
	{"1700,05", nil, n{170005}, n{1700050}},
	{"1700,05k", n{1700050}, n{170005000}, n{1700050000}},
	{"1700.25", nil, n{170025}, n{1700250}},
	{"1700.25k", n{1700250}, n{170025000}, n{1700250000}},
	{"1700,25", nil, n{170025}, n{1700250}},
	{"1700,25k", n{1700250}, n{170025000}, n{1700250000}},
	{"1700.250", nil, n{170025}, n{1700250}},
	{"1700.250k", n{1700250}, n{170025000}, n{1700250000}},
	{"1700,250", nil, n{170025}, n{1700250}},
	{"1700,250k", n{1700250}, n{170025000}, n{1700250000}},
	{"1700.2500", nil, n{170025}, n{1700250}},
	{"1700.2500k", n{1700250}, n{170025000}, n{1700250000}},
	{"1700,2500", nil, n{170025}, n{1700250}},
	{"1700,2500k", n{1700250}, n{170025000}, n{1700250000}},
	{"1700.000", n{1700}, n{170000}, n{1700000}},
	{"1700.000k", n{1700000}, n{170000000}, n{1700000000}},
	{"1700,000", n{1700}, n{170000}, n{1700000}},
	{"1700,000k", n{1700000}, n{170000000}, n{1700000000}},
	{"1700.234", nil, nil, n{1700234}},
	{"1700.234k", n{1700234}, n{170023400}, n{1700234000}},
	{"1700,234", nil, nil, n{1700234}},
	{"1700,234k", n{1700234}, n{170023400}, n{1700234000}},
	{"1700.2345", nil, nil, nil},
	{"1700.2345k", nil, n{170023450}, n{1700234500}},
	{"1700,2345", nil, nil, nil},
	{"1700,2345k", nil, n{170023450}, n{1700234500}},
	{"1700.0000", n{1700}, n{170000}, n{1700000}},
	{"1700.0000k", n{1700000}, n{170000000}, n{1700000000}},
	{"1700,0000", n{1700}, n{170000}, n{1700000}},
	{"1700,0000k", n{1700000}, n{170000000}, n{1700000000}},
	{"1,700", n{1700}, n{170, 170000}, n{1700, 1700000}},
	{"1,700k", n{1700, 1700000}, n{170000, 170000000}, n{1700000, 1700000000}},
	{"1,700.5", nil, n{170050}, n{1700500}},
	{"1,700.5k", n{1700500}, n{170050000}, n{1700500000}},
	{"1,700,5", nil, n{170050}, n{1700500}},
	{"1,700,5k", n{1700500}, n{170050000}, n{1700500000}},
	{"1,700.50", nil, n{170050}, n{1700500}},
	{"1,700.50k", n{1700500}, n{170050000}, n{1700500000}},
	{"1,700,50", nil, n{170050}, n{1700500}},
	{"1,700,50k", n{1700500}, n{170050000}, n{1700500000}},
	{"1,700.500", nil, n{170050}, n{1700500}},
	{"1,700.500k", n{1700500}, n{170050000}, n{1700500000}},
	{"1,700,500", n{1700500}, n{170050000}, n{1700500000}},
	{"1,700,500k", n{1700500000}, n{170050000000}, n{1700500000000}},
	{"1,700.5000", nil, n{170050}, n{1700500}},
	{"1,700.5000k", n{1700500}, n{170050000}, n{1700500000}},
	{"1,700,5000", nil, nil, nil},
	{"1,700,5000k", nil, nil, nil},
	{"1,700.05", nil, n{170005}, n{1700050}},
	{"1,700.05k", n{1700050}, n{170005000}, n{1700050000}},
	{"1,700,05", nil, n{170005}, n{1700050}},
	{"1,700,05k", n{1700050}, n{170005000}, n{1700050000}},
	{"1,700.25", nil, n{170025}, n{1700250}},
	{"1,700.25k", n{1700250}, n{170025000}, n{1700250000}},
	{"1,700,25", nil, n{170025}, n{1700250}},
	{"1,700,25k", n{1700250}, n{170025000}, n{1700250000}},
	{"1,700.250", nil, n{170025}, n{1700250}},
	{"1,700.250k", n{1700250}, n{170025000}, n{1700250000}},
	{"1,700,250", n{1700250}, n{170025000}, n{1700250000}},
	{"1,700,250k", n{1700250000}, n{170025000000}, n{1700250000000}},
	{"1,700.2500", nil, n{170025}, n{1700250}},
	{"1,700.2500k", n{1700250}, n{170025000}, n{1700250000}},
	{"1,700,2500", nil, nil, nil},
	{"1,700,2500k", nil, nil, nil},
	{"1,700.000", n{1700}, n{170000}, n{1700000}},
	{"1,700.000k", n{1700000}, n{170000000}, n{1700000000}},
	{"1,700,000", n{1700000}, n{170000000}, n{1700000000}},
	{"1,700,000k", n{1700000000}, n{170000000000}, n{1700000000000}},
	{"1,700.234", nil, nil, n{1700234}},
	{"1,700.234k", n{1700234}, n{170023400}, n{1700234000}},
	{"1,700,234", n{1700234}, n{170023400}, n{1700234000}},
	{"1,700,234k", n{1700234000}, n{170023400000}, n{1700234000000}},
	{"1,700.2345", nil, nil, nil},
	{"1,700.2345k", nil, n{170023450}, n{1700234500}},
	{"1,700,2345", nil, nil, nil},
	{"1,700,2345k", nil, nil, nil},
	{"1,700.0000", n{1700}, n{170000}, n{1700000}},
	{"1,700.0000k", n{1700000}, n{170000000}, n{1700000000}},
	{"1,700,0000", nil, nil, nil},
	{"1,700,0000k", nil, nil, nil},
	{"1.700", n{1700}, n{170, 170000}, n{1700, 1700000}},
	{"1.700k", n{1700, 1700000}, n{170000, 170000000}, n{1700000, 1700000000}},
	{"1.700.5", nil, n{170050}, n{1700500}},
	{"1.700.5k", n{1700500}, n{170050000}, n{1700500000}},
	{"1.700,5", nil, n{170050}, n{1700500}},
	{"1.700,5k", n{1700500}, n{170050000}, n{1700500000}},
	{"1.700.50", nil, n{170050}, n{1700500}},
	{"1.700.50k", n{1700500}, n{170050000}, n{1700500000}},
	{"1.700,50", nil, n{170050}, n{1700500}},
	{"1.700,50k", n{1700500}, n{170050000}, n{1700500000}},
	{"1.700.500", n{1700500}, n{170050000}, n{1700500000}},
	{"1.700.500k", n{1700500000}, n{170050000000}, n{1700500000000}},
	{"1.700,500", nil, n{170050}, n{1700500}},
	{"1.700,500k", n{1700500}, n{170050000}, n{1700500000}},
	{"1.700.5000", nil, nil, nil},
	{"1.700.5000k", nil, nil, nil},
	{"1.700,5000", nil, n{170050}, n{1700500}},
	{"1.700,5000k", n{1700500}, n{170050000}, n{1700500000}},
	{"1.700.05", nil, n{170005}, n{1700050}},
	{"1.700.05k", n{1700050}, n{170005000}, n{1700050000}},
	{"1.700,05", nil, n{170005}, n{1700050}},
	{"1.700,05k", n{1700050}, n{170005000}, n{1700050000}},
	{"1.700.25", nil, n{170025}, n{1700250}},
	{"1.700.25k", n{1700250}, n{170025000}, n{1700250000}},
	{"1.700,25", nil, n{170025}, n{1700250}},
	{"1.700,25k", n{1700250}, n{170025000}, n{1700250000}},
	{"1.700.250", n{1700250}, n{170025000}, n{1700250000}},
	{"1.700.250k", n{1700250000}, n{170025000000}, n{1700250000000}},
	{"1.700,250", nil, n{170025}, n{1700250}},
	{"1.700,250k", n{1700250}, n{170025000}, n{1700250000}},
	{"1.700.2500", nil, nil, nil},
	{"1.700.2500k", nil, nil, nil},
	{"1.700,2500", nil, n{170025}, n{1700250}},
	{"1.700,2500k", n{1700250}, n{170025000}, n{1700250000}},
	{"1.700.000", n{1700000}, n{170000000}, n{1700000000}},
	{"1.700.000k", n{1700000000}, n{170000000000}, n{1700000000000}},
	{"1.700,000", n{1700}, n{170000}, n{1700000}},
	{"1.700,000k", n{1700000}, n{170000000}, n{1700000000}},
	{"1.700.234", n{1700234}, n{170023400}, n{1700234000}},
	{"1.700.234k", n{1700234000}, n{170023400000}, n{1700234000000}},
	{"1.700,234", nil, nil, n{1700234}},
	{"1.700,234k", n{1700234}, n{170023400}, n{1700234000}},
	{"1.700.2345", nil, nil, nil},
	{"1.700.2345k", nil, nil, nil},
	{"1.700,2345", nil, nil, nil},
	{"1.700,2345k", nil, n{170023450}, n{1700234500}},
	{"1.700.0000", nil, nil, nil},
	{"1.700.0000k", nil, nil, nil},
	{"1.700,0000", n{1700}, n{170000}, n{1700000}},
	{"1.700,0000k", n{1700000}, n{170000000}, n{1700000000}},
	{"1 700", n{1700}, n{170000}, n{1700000}},
	{"1 700k", n{1700000}, n{170000000}, n{1700000000}},
	{"1 700.5", nil, n{170050}, n{1700500}},
	{"1 700.5k", n{1700500}, n{170050000}, n{1700500000}},
	{"1 700,5", nil, n{170050}, n{1700500}},
	{"1 700,5k", n{1700500}, n{170050000}, n{1700500000}},
	{"1 700.50", nil, n{170050}, n{1700500}},
	{"1 700.50k", n{1700500}, n{170050000}, n{1700500000}},
	{"1 700,50", nil, n{170050}, n{1700500}},
	{"1 700,50k", n{1700500}, n{170050000}, n{1700500000}},
	{"1 700.500", nil, n{170050}, n{1700500}},
	{"1 700.500k", n{1700500}, n{170050000}, n{1700500000}},
	{"1 700,500", nil, n{170050}, n{1700500}},
	{"1 700,500k", n{1700500}, n{170050000}, n{1700500000}},
	{"1 700.5000", nil, n{170050}, n{1700500}},
	{"1 700.5000k", n{1700500}, n{170050000}, n{1700500000}},
	{"1 700,5000", nil, n{170050}, n{1700500}},
	{"1 700,5000k", n{1700500}, n{170050000}, n{1700500000}},
	{"1 700.05", nil, n{170005}, n{1700050}},
	{"1 700.05k", n{1700050}, n{170005000}, n{1700050000}},
	{"1 700,05", nil, n{170005}, n{1700050}},
	{"1 700,05k", n{1700050}, n{170005000}, n{1700050000}},
	{"1 700.25", nil, n{170025}, n{1700250}},
	{"1 700.25k", n{1700250}, n{170025000}, n{1700250000}},
	{"1 700,25", nil, n{170025}, n{1700250}},
	{"1 700,25k", n{1700250}, n{170025000}, n{1700250000}},
	{"1 700.250", nil, n{170025}, n{1700250}},
	{"1 700.250k", n{1700250}, n{170025000}, n{1700250000}},
	{"1 700,250", nil, n{170025}, n{1700250}},
	{"1 700,250k", n{1700250}, n{170025000}, n{1700250000}},
	{"1 700.2500", nil, n{170025}, n{1700250}},
	{"1 700.2500k", n{1700250}, n{170025000}, n{1700250000}},
	{"1 700,2500", nil, n{170025}, n{1700250}},
	{"1 700,2500k", n{1700250}, n{170025000}, n{1700250000}},
	{"1 700.000", n{1700}, n{170000}, n{1700000}},
	{"1 700.000k", n{1700000}, n{170000000}, n{1700000000}},
	{"1 700,000", n{1700}, n{170000}, n{1700000}},
	{"1 700,000k", n{1700000}, n{170000000}, n{1700000000}},
	{"1 700.234", nil, nil, n{1700234}},
	{"1 700.234k", n{1700234}, n{170023400}, n{1700234000}},
	{"1 700,234", nil, nil, n{1700234}},
	{"1 700,234k", n{1700234}, n{170023400}, n{1700234000}},
	{"1 700.2345", nil, nil, nil},
	{"1 700.2345k", nil, n{170023450}, n{1700234500}},
	{"1 700,2345", nil, nil, nil},
	{"1 700,2345k", nil, n{170023450}, n{1700234500}},
	{"1 700.0000", n{1700}, n{170000}, n{1700000}},
	{"1 700.0000k", n{1700000}, n{170000000}, n{1700000000}},
	{"1 700,0000", n{1700}, n{170000}, n{1700000}},
	{"1 700,0000k", n{1700000}, n{170000000}, n{1700000000}},
}

// Every written form, after a symbol or before a code, has exactly its
// readings for each currency; "m" is not read.
func TestEveryWrittenFormHasExactlyItsReadings(t *testing.T) {
	require.Len(t, readerForms, 250)
	for _, row := range readerForms {
		for _, c := range []struct {
			decimals     int
			symbol, code string
			want         []int64
		}{{0, "¥", "JPY", row.jpy}, {2, "$", "USD", row.usd}, {3, "KWD ", "KWD", row.kwd}} {
			for _, text := range []string{c.symbol + row.number, row.number + " " + c.code} {
				got := moneyAmounts(text, c.decimals)
				slices.Sort(got)
				assert.Equal(t, c.want, slices.Compact(got), "%q at %d decimals", text, c.decimals)
				if !strings.HasSuffix(row.number, "k") {
					million := strings.Replace(text, row.number, row.number+"m", 1)
					assert.Empty(t, moneyAmounts(million, c.decimals), "%q", million)
				}
			}
		}
	}
}

// baselineNumber and baselineReadings are the two-decimal reader as it was
// before amounts were read at their currency's scale (evidencebook#1863),
// kept so that every number it read is still read.
var baselineNumber = regexp.MustCompile(`\d{1,3}(?:[,. '’\x{00a0}\x{202f}]\d{3})+(?:[.,]\d{1,2})?|\d+(?:[.,]\d{1,2})?`)

func baselineReadings(num string) []int64 {
	parse := func(whole, frac string) int64 {
		digits := strings.Map(func(r rune) rune {
			if r < '0' || r > '9' {
				return -1
			}
			return r
		}, whole)
		w, _ := strconv.ParseInt(digits, 10, 64)
		f, _ := strconv.ParseInt((frac + "00")[:2], 10, 64)
		return w*100 + f
	}
	mark := strings.LastIndexAny(num, ".,")
	if mark < 0 {
		return []int64{parse(num, "")}
	}
	switch tail := num[mark+1:]; {
	case len(tail) <= 2:
		return []int64{parse(num[:mark], tail)}
	case len(tail) == 3 && strings.Count(num, ".")+strings.Count(num, ",") == 1:
		return []int64{parse(num, ""), parse(num[:mark], tail[:2])}
	}
	return []int64{parse(num, "")}
}

func baselineAmounts(text string) []int64 {
	low := strings.ToLower(foldText(text))
	var out []int64
	for _, loc := range baselineNumber.FindAllStringIndex(low, -1) {
		start, end := loc[0], loc[1]
		if start > 0 && isMoneyGlue(low[start-1]) && !codeBefore(low, start) ||
			end < len(low) && isMoneyGlue(low[end]) && !strings.HasPrefix(low[end:], "k") && !codeAfter(low, end) {
			continue
		}
		thousands := strings.HasPrefix(low[end:], "k") && (end+1 == len(low) || !isLetterByte(low[end+1]))
		after := end
		if thousands {
			after++
		}
		if !isMoney(low, start, after) {
			continue
		}
		for _, v := range baselineReadings(low[start:end]) {
			if thousands {
				v *= 1000
			}
			out = append(out, v)
		}
	}
	return out
}

// Every number of up to four groups under every mix of separators, with and
// without decimals and a "k": the reading of all its digits that the earlier
// reader gave is still given, and it reads as nothing only where that reader
// read nothing. The exception is a last mark that can only be decimal: written
// once, and unlike a separator before it.
func TestNoNumberTheEarlierReaderReadIsLost(t *testing.T) {
	separators := []string{",", ".", " ", "'", "’", " ", " "}
	var numbers []string
	var grow func(n string, depth int)
	grow = func(n string, depth int) {
		numbers = append(numbers, n)
		for _, d := range []string{".5", ",5", ".50", ",00", ".5000", ",2345"} {
			numbers = append(numbers, n+d)
		}
		if depth == 3 {
			return
		}
		for _, s := range separators {
			for _, group := range []string{"000", "500", "234"} {
				grow(n+s+group, depth+1)
			}
		}
	}
	for _, lead := range []string{"7", "17", "170", "1700"} {
		grow(lead, 0)
	}
	require.Len(t, numbers, 272272)

	var lost []string
	for _, num := range numbers {
		once, decimalOnly, pastTheCent := false, false, false
		if i := strings.LastIndexAny(num, ".,"); i >= 0 {
			mark := num[i : i+1]
			once = strings.Count(num, mark) == 1
			decimalOnly = once && strings.ContainsFunc(num[:i], func(r rune) bool { return (r < '0' || r > '9') && string(r) != mark })
			pastTheCent = once && len(strings.TrimRight(num[i+1:], "0")) > 2
		}
		for _, k := range []string{"", "k"} {
			text := "limit $" + num + k
			before := baselineAmounts(text)
			if len(before) == 0 {
				continue
			}
			now := moneyAmounts(text, 2)
			if len(now) == 0 && !pastTheCent || !decimalOnly && !slices.Contains(now, slices.Max(before)) {
				lost = append(lost, text)
			}
		}
	}
	assert.Empty(t, lost[:min(len(lost), 20)], "%d lost", len(lost))
}
