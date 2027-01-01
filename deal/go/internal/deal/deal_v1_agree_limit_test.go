package deal

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
	"github.com/action-state-group/capsule-evidence/capsulectl/cli"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	evidencecli "github.com/action-state-group/capsule-evidence/capsulectl/cli"
)

func init() { requireNotedRequest = false }

// `deal agree` seals nothing the person was not asked about (actionstate#3499):
// an offer above the most a buyer will pay or below the least a seller will
// take, their own or a received one, and a deal with no noted request.
func TestAgreeHoldsThePersonsPriceLimit(t *testing.T) {
	requireNotedRequest = true
	t.Cleanup(func() { requireNotedRequest = false })
	// The buyer offers a lamp at 60.00; the seller takes the offer.
	setup := func(t *testing.T) (seller, buyer v1Side, offer, dealID string) {
		seller, buyer = newV1Side(t), newV1Side(t)
		file := filepath.Join(t.TempDir(), "offer.json")
		sent := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", file)
		seller.act(t)
		dealRun(t, "receive", file)
		return seller, buyer, sent["offer"].(string), sent["deal_id"].(string)
	}
	agree := func(t *testing.T, offer string) (args []string, out string) {
		out = filepath.Join(t.TempDir(), "agreement.json")
		return []string{"agree", offer, "--admit", sealAdmit(t, "GO"), "--out", out}, out
	}
	first := func(t *testing.T, dealID, input string) {
		dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--opening", writeJSON(t, v1Opening), "--input", writeJSON(t, input))
	}
	note := func(t *testing.T, dealID, input string) map[string]any {
		return dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, input))
	}
	confirm := func(t *testing.T, dealID string, asked map[string]any) {
		dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", asked["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes")
	}

	t.Run("a received offer below the seller's lowest price, and nothing noted", func(t *testing.T) {
		_, _, offer, dealID := setup(t)
		args, _ := agree(t, offer)
		assert.Contains(t, v1Err(t, args...), "what the person asked for is not noted on this deal")
		first(t, dealID, `{"verbatim":"sell it, at least 70","party_role":"seller","min_total_minor":7000}`)
		assert.Contains(t, v1Err(t, args...), "the offer is $60.00, below the lowest price you will take, $70.00")
		asked := note(t, dealID, `{"verbatim":"60 is fine","min_total_minor":6000}`)
		assert.Contains(t, v1Err(t, args...), "below the lowest price", "proposed, not confirmed")
		confirm(t, dealID, asked)
		dealRun(t, args...)
	})

	t.Run("the buyer's own offer above their limit, no limit said by the seller", func(t *testing.T) {
		_, buyer, offer, dealID := setup(t)
		first(t, dealID, `{"verbatim":"sell it, any price","party_role":"seller"}`)
		args, agreement := agree(t, offer)
		dealRun(t, args...)

		buyer.act(t)
		dealRun(t, "receive", agreement)
		args, _ = agree(t, offer)
		assert.Contains(t, v1Err(t, args...), "the person said there is no limit", "nothing noted")
		first(t, dealID, `{"verbatim":"a lamp, at most 50","party_role":"buyer","max_total_minor":5000}`)
		assert.Contains(t, v1Err(t, args...), "the offer is $60.00, over the most you will pay, $50.00")
		confirm(t, dealID, note(t, dealID, `{"verbatim":"up to 60","max_total_minor":6000}`))
		dealRun(t, args...)
		// Written again as it was, whatever the notes say now.
		note(t, dealID, `{"verbatim":"at most 10","max_total_minor":1000}`)
		dealRun(t, args...)
	})
}

// What the limit is held against, on offers that state their money in more
// than one place.
func TestAgreedTotal(t *testing.T) {
	row := func(amount int64, currency string) string {
		return fmt.Sprintf(`{"id":"r","owed_by":"buyer","owed":{"amount_minor":%d,"currency":%q}}`, amount, currency)
	}
	for _, c := range []struct {
		name, terms, rows, role string
		want                    string
		mixed                   bool
	}{
		{"rows alone", `{"currency":"USD"}`, row(4000, "USD") + "," + row(2000, "USD"), "buyer", "6000", false},
		{"a buyer is held to the larger", `{"currency":"USD","price_minor":5000}`, row(6000, "USD"), "buyer", "6000", false},
		{"a seller is held to the smaller", `{"currency":"USD","price_minor":5000}`, row(6000, "USD"), "seller", "5000", false},
		{"a row takes nothing off", `{"currency":"USD"}`, row(6000, "USD") + "," + row(-2000, "USD"), "buyer", "6000", false},
		{"a deposit alone, for a buyer", `{"currency":"USD","deposit_minor":9000}`, "", "buyer", "9000", false},
		{"a deposit is no price for a seller", `{"currency":"USD","deposit_minor":9000}`, "", "seller", "", false},
		{"two currencies", `{"currency":"USD","price_minor":100}`, row(6000, "EUR"), "buyer", "6000", true},
		{"rows past the type", `{"currency":"USD"}`, row(9e18, "USD") + "," + row(9e18, "USD"), "buyer", "9223372036854775807", false},
		{"no amount", `{"currency":"USD"}`, "", "buyer", "", false},
	} {
		var prop xdealv1.ProposeBody
		require.NoError(t, json.Unmarshal([]byte(`{"terms":`+c.terms+`,"terms_rows":{"rows":[`+c.rows+`]}}`), &prop), c.name)
		got, _, mixed := agreedTotal(&prop, c.role)
		s := ""
		if got != nil {
			s = fmt.Sprint(*got)
		}
		assert.Equal(t, c.want, s, c.name)
		assert.Equal(t, c.mixed, mixed, c.name)
	}
}

// A buyer can note its request on an offer that says how the item reaches it,
// so it can agree to one.
func TestABuyerAgreesToAnOfferThatStatesTheHandover(t *testing.T) {
	h := newHandshakeV1With(t, func(key string) string {
		shipped := strings.Replace(offerTo(key), `"item":`, `"handover": "shipped", "item":`, 1)
		require.Contains(t, shipped, "handover")
		return shipped
	})
	requireNotedRequest = true
	t.Cleanup(func() { requireNotedRequest = false })
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--input", writeJSON(t, v1CoveringIntent), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json"))
}

// The retail rules judge the larger of the price and what the buyer's rows
// owe, so an offer that agreement would hold over the limit is not admitted.
func TestRetailAdmitJudgesWhatTheRowsOwe(t *testing.T) {
	approvedRetail(t)
	offer := strings.Replace(retailOffer(4000), `"amount_minor": 4000`, `"amount_minor": 6000`, 1)
	require.Contains(t, offer, `"amount_minor": 6000`)
	res := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))
	dealID := res["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"a lamp, at most 50","max_total_minor":5000}`), "--opening", writeJSON(t, v1Opening))
	out, err := invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrRefused, out)
	assert.Contains(t, out, `"verdict":"LIMIT"`)
}

// What the person is told when an agreement is refused: why, and what to
// say next, never "something went wrong" and no command.
func TestAnAgreeRefusalSaysWhyToThePerson(t *testing.T) {
	requireNotedRequest = true
	t.Cleanup(func() { requireNotedRequest = false })
	seller, buyer := newV1Side(t), newV1Side(t)
	file := filepath.Join(t.TempDir(), "offer.json")
	sent := dealRun(t, "offer", "--input", writeJSON(t, offerTo(seller.party.signer)), "--out", file)
	offer, dealID := sent["offer"].(string), sent["deal_id"].(string)
	said := func() string {
		out, err := invoke(t, "", "--profile", "deal", "deal", "agree", offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json"))
		require.Error(t, err)
		var res struct{ Say, Requirement string }
		require.NoError(t, json.NewDecoder(strings.NewReader(out[strings.Index(out, "{"):])).Decode(&res), out)
		assert.Equal(t, "input", res.Requirement)
		assert.NotContains(t, res.Say, "deal note")
		return res.Say
	}
	note := func(input string, more ...string) {
		dealRun(t, append([]string{"note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, input)}, more...)...)
	}

	seller.act(t)
	dealRun(t, "receive", file)
	assert.Equal(t, "I haven't agreed yet: I don't have what you asked for noted. Tell me the least you will take, or that there's no limit.", said())
	note(`{"verbatim":"at least 70","party_role":"seller","min_total_minor":7000}`, "--opening", writeJSON(t, v1Opening))
	assert.Equal(t, "I haven't agreed: the offer is $60, below the least you will take, $70. If you'll take less, tell me the least you will take now.", said())
	note(`{"verbatim":"any price","min_total_minor":0}`)

	buyer.act(t)
	assert.Equal(t, "I haven't agreed yet: I don't have what you asked for noted. Tell me the most you will pay, or that there's no limit.", said())
	note(v1BuyerIntent, "--opening", writeJSON(t, v1Opening))
	assert.Equal(t, "I haven't agreed: the offer is $60, over the most you will pay, $50. If you'll pay more, tell me the most you will pay now.", said())
}

// unpricedOfferTo is offerTo with every amount taken out.
func unpricedOfferTo(t *testing.T) func(key string) string {
	return func(key string) string {
		var offer map[string]any
		require.NoError(t, json.Unmarshal([]byte(offerTo(key)), &offer))
		delete(offer["terms"].(map[string]any), "price_minor")
		delete(offer["terms"].(map[string]any), "deposit_minor")
		for _, r := range offer["terms_rows"].(map[string]any)["rows"].([]any) {
			if owed, ok := r.(map[string]any)["owed"].(map[string]any); ok {
				delete(owed, "amount_minor")
				delete(owed, "currency")
			}
		}
		b, err := json.Marshal(offer)
		require.NoError(t, err)
		return string(b)
	}
}

// While a limit is noted, an offer with no total is not agreed, on either
// side, and no later note takes the limit away (actionstate#3650).
func TestAgreeRefusesAnOfferWithNoTotalUnderALimit(t *testing.T) {
	unpriced := unpricedOfferTo(t)
	for _, c := range []struct{ role, limit, said string }{
		{"buyer", `"max_total_minor":5000`, "$50"},
		{"seller", `"min_total_minor":7000`, "$70"},
	} {
		t.Run(c.role, func(t *testing.T) {
			requireNotedRequest = false
			t.Cleanup(func() { requireNotedRequest = false })
			seller, buyer := newV1Side(t), newV1Side(t)
			file := filepath.Join(t.TempDir(), "offer.json")
			sent := dealRun(t, "offer", "--input", writeJSON(t, unpriced(seller.party.signer)), "--out", file)
			offer, dealID := sent["offer"].(string), sent["deal_id"].(string)
			if c.role == "seller" {
				seller.act(t)
				dealRun(t, "receive", file)
			} else {
				buyer.act(t)
			}
			requireNotedRequest = true
			dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--opening", writeJSON(t, v1Opening),
				"--input", writeJSON(t, `{"verbatim":"mind my limit",`+c.limit+`}`))
			args := []string{"agree", offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json")}
			out, err := invoke(t, "", append([]string{"--profile", "deal", "deal"}, args...)...)
			require.ErrorIs(t, err, cli.ErrRefused)
			assert.Contains(t, out, "the offer states no total price, so I can't check it against your limit of "+c.said)

			// A note cannot say there is no limit: one that leaves it out changes
			// nothing, and the most a yes can do is move it.
			assert.Contains(t, v1Err(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"there is no limit"}`)),
				"changes nothing the user asked")
			moved := `"max_total_minor":100000000`
			if c.role == "seller" {
				moved = `"min_total_minor":0`
			}
			asked := dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"any price",`+moved+`}`))
			dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", asked["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes")
			assert.Contains(t, v1Err(t, args...), "the offer states no total")
		})
	}
}

// With no limit noted, an offer with no total is agreed as before (#3650).
func TestAgreeTakesAnOfferWithNoTotalWhereNoLimitIsNoted(t *testing.T) {
	requireNotedRequest = false
	h := newHandshakeV1With(t, unpricedOfferTo(t))
	requireNotedRequest = true
	t.Cleanup(func() { requireNotedRequest = false })
	h.buyer.act(t)
	dealRun(t, "receive", h.sellerAgree)
	dealRun(t, "note", "--deal", h.dealID, "--kind", "intent", "--opening", writeJSON(t, v1Opening),
		"--input", writeJSON(t, `{"verbatim":"buy the lamp, there is no limit"}`))
	dealRun(t, "agree", h.offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json"))
}

func TestOrderTotalOfAnOffer(t *testing.T) {
	price := int64(6000)
	for _, c := range []struct {
		quantity, want int64
		ok             bool
	}{
		{0, 6000, true}, {1, 6000, true}, {2, 12000, true},
		{-1, math.MaxInt64, false}, {math.MaxInt64 / 2, math.MaxInt64, false},
	} {
		got, ok := orderTotal(&price, c.quantity)
		require.NotNil(t, got)
		assert.Equal(t, c.want, *got, "quantity %d", c.quantity)
		assert.Equal(t, c.ok, ok, "quantity %d", c.quantity)
	}
	got, ok := orderTotal(nil, 2)
	assert.Nil(t, got)
	assert.True(t, ok)
}

func TestACheckoutStatingNoWholeUnitIsRefused(t *testing.T) {
	for _, in := range []string{`{"terms":{"quantity":0}}`, `{"terms":{"quantity":-1}}`} {
		assert.ErrorContains(t, checkStatedQuantity([]byte(in)), "quantity below one", in)
	}
	for _, in := range []string{`{}`, `{"terms":{}}`, `{"terms":{"quantity":2}}`} {
		assert.NoError(t, checkStatedQuantity([]byte(in)), in)
	}
}

// twoLamps is an offer of two lamps at 60.00 whose buyer row states one.
func twoLamps() string {
	offer := strings.Replace(retailOffer(6000), `"price_minor": 6000`, `"quantity": 2, "price_minor": 6000`, 1)
	// Rows owing the price of one of two would be refused as the offer is
	// written (actionstate#4515).
	return strings.Replace(offer, `"amount_minor": 6000`, `"amount_minor": 7000`, 1)
}

// The retail rules and the agreement read a limit against the order's total.
func TestTheLimitIsReadAgainstTheOrdersTotal(t *testing.T) {
	approvedRetail(t)
	res := dealRun(t, "offer", "--input", writeJSON(t, twoLamps()), "--out", filepath.Join(t.TempDir(), "offer.json"))
	dealID := res["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input",
		writeJSON(t, `{"verbatim":"two lamps, at most 100","max_total_minor":10000}`), "--opening", writeJSON(t, v1Opening))
	out, err := invoke(t, "", admitPackArgs(dealID, t)...)
	require.ErrorIs(t, err, evidencecli.ErrRefused, out)
	assert.Contains(t, out, `"verdict":"LIMIT"`)
}

func TestAgreementReadsTheLimitAgainstTheOrdersTotal(t *testing.T) {
	requireNotedRequest = true
	t.Cleanup(func() { requireNotedRequest = false })
	seller, _ := newV1Side(t), newV1Side(t)
	offer := strings.Replace(offerTo(seller.party.signer), `"terms": {"item": "lamp", "currency": "USD"}`,
		`"terms": {"item": "lamp", "quantity": 2, "price_minor": 6000, "currency": "USD"}`, 1)
	// Rows owing the price of one of two would be refused as the offer is
	// written (actionstate#4515).
	offer = strings.Replace(offer, `"amount_minor": 6000`, `"amount_minor": 7000`, 1)
	require.Contains(t, offer, `"quantity": 2`)
	sent := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))
	dealRun(t, "note", "--deal", sent["deal_id"].(string), "--kind", "intent", "--input",
		writeJSON(t, fmt.Sprintf(`{"verbatim":"two lamps, at most 100","max_total_minor":%d}`, 10000)), "--opening", writeJSON(t, v1Opening))
	assert.Contains(t, v1Err(t, "agree", sent["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json")), "$120.00")
}

// An order past any amount is not agreed, limit noted or not; rows above the
// order (shipping, tax) are what the limit is read against.
func TestAgreedTotalAboveTheProductAndPastAnyAmount(t *testing.T) {
	var prop xdealv1.ProposeBody
	require.NoError(t, json.Unmarshal([]byte(`{"terms":{"currency":"USD","quantity":2,"price_minor":6000},"terms_rows":{"rows":[{"id":"r","owed_by":"buyer","owed":{"amount_minor":14000,"currency":"USD"}}]}}`), &prop))
	held, _, _ := agreedTotal(&prop, "buyer")
	require.NotNil(t, held)
	assert.Equal(t, int64(14000), *held)

	approvedRetail(t)
	past := strings.Replace(retailOffer(6000), `"price_minor": 6000`, `"quantity": 9007199254740991, "price_minor": 9007199254740991`, 1)
	res := dealRun(t, "offer", "--input", writeJSON(t, past), "--out", filepath.Join(t.TempDir(), "offer.json"))
	assert.Contains(t, v1Err(t, "agree", res["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json")), "no amount an order can come to")
}

// The limit is read against the larger of price x quantity and what the
// buyer's rows owe: understated rows do not hide the price, shipping on top
// counts, a discount within the limit is agreed, and one over it only by the
// listed price is refused with both figures. A deposit and a balance are two
// rows.
func TestAgreementReadsTheLargerOfPriceAndRows(t *testing.T) {
	row := func(id string, amount int64) string {
		return fmt.Sprintf(`{"id":%q,"owed_by":"buyer","owed":{"amount_minor":%d,"currency":"USD"},"due":{"at":"2099-12-01T00:00:00Z"},"window_end":{"at":"2099-12-05T00:00:00Z"}}`, id, amount)
	}
	for _, c := range []struct {
		name         string
		price, limit int64
		rows         []string
		refused      []string
	}{
		{"understated", 6000, 10000, []string{row("pay", 7000)}, []string{"at the listed price the order comes to $120.00", "owe $70.00"}},
		{"shipping on top", 4000, 8500, []string{row("pay", 9000)}, []string{"$90.00"}},
		{"discount within the limit", 6000, 13000, []string{row("pay", 10000)}, nil},
		{"discount over it by list price", 6000, 10000, []string{row("pay", 10000)}, []string{"at the listed price the order comes to $120.00", "owe $100.00"}},
		{"deposit and balance", 4000, 10000, []string{row("deposit", 4000), row("balance", 4000)}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			requireNotedRequest = true
			t.Cleanup(func() { requireNotedRequest = false })
			newV1Side(t)
			var in map[string]any
			require.NoError(t, json.Unmarshal([]byte(v1OfferInput), &in))
			in["terms"] = map[string]any{"item": "lamp", "quantity": 2, "price_minor": c.price, "currency": "USD"}
			var rows []any
			require.NoError(t, json.Unmarshal([]byte("["+strings.Join(c.rows, ",")+"]"), &rows))
			in["terms_rows"].(map[string]any)["rows"] = rows
			b, err := json.Marshal(in)
			require.NoError(t, err)
			sent := dealRun(t, "offer", "--input", writeJSON(t, string(b)), "--out", filepath.Join(t.TempDir(), "offer.json"))
			dealRun(t, "note", "--deal", sent["deal_id"].(string), "--kind", "intent", "--input",
				writeJSON(t, fmt.Sprintf(`{"verbatim":"two lamps","max_total_minor":%d}`, c.limit)), "--opening", writeJSON(t, v1Opening))
			agree := []string{"agree", sent["offer"].(string), "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json")}
			if c.refused == nil {
				assert.NotEmpty(t, dealRun(t, agree...)["agreement"])
				return
			}
			said := v1Err(t, agree...)
			for _, want := range c.refused {
				assert.Contains(t, said, want)
			}
		})
	}
}

// Where the rows owe less than the listed total, both figures are said: on a
// refused admission, and as a note on an agreement the limit allows.
func TestBothFiguresAreSaidWhenTheRowsOweLess(t *testing.T) {
	for _, c := range []struct {
		limit    int64
		admitted bool
	}{{10000, false}, {15000, true}} {
		approvedRetail(t)
		offer := strings.Replace(retailOffer(6000), `"price_minor": 6000`, `"quantity": 2, "price_minor": 6000`, 1)
		offer = strings.Replace(offer, `"amount_minor": 6000`, `"amount_minor": 10000`, 1)
		res := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))
		dealID := res["deal_id"].(string)
		dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input",
			writeJSON(t, fmt.Sprintf(`{"verbatim":"two lamps","max_total_minor":%d}`, c.limit)), "--opening", writeJSON(t, v1Opening))
		if !c.admitted {
			out, err := invoke(t, "", admitPackArgs(dealID, t)...)
			require.ErrorIs(t, err, evidencecli.ErrRefused, out)
			assert.Contains(t, out, "At the listed price this comes to $120, more than the $100 you set.")
			assert.Contains(t, out, "The offer says you pay $100.")
			continue
		}
		require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"])
		agreed := dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "a.json"))
		assert.Contains(t, agreed["say"], "At the listed price the order comes to $120; the offer says you pay $100. I will ask you before I pay.")
	}
}

// A charge within the limit on an order whose listed total is over it names
// the listed figure beside the limit.
func TestAPayCardOverOnlyByTheListedPriceSaysSo(t *testing.T) {
	w, _ := evidencecli.ActiveWording(evidencecli.Profile{})
	money := func(m int64) string { return formatMoney(m, "USD") }
	price, limit, charge := int64(6000), int64(10000), int64(10000)
	state := dealState{}
	state.intent.MaxTotalMinor = &limit
	r := dealCheckResult{Differences: []dealDifference{{Rule: "over_limit"}}}
	line := cardFactsLine(w, state, dealSnapshot{Action: "pay", AmountMinor: &charge}, r, dealTerms{Quantity: 2, PriceMinor: &price}, money, money, true, true, nil)
	assert.Contains(t, line, "At the listed price the order comes to $120.00, over your $100.00 per-order limit")
	// A charge over the limit is said as before.
	charge = 12000
	line = cardFactsLine(w, state, dealSnapshot{Action: "pay", AmountMinor: &charge}, r, dealTerms{Quantity: 2, PriceMinor: &price}, money, money, true, true, nil)
	assert.NotContains(t, line, "listed price")
	// The listed total is said once.
	charge = 10000
	r.Differences = append(r.Differences, dealDifference{Rule: "promised_ask", Field: offerOwesField, Text: "at the listed price it comes to $120" + offerFactsSep + "the offer says you pay $90"})
	line = cardFactsLine(w, state, dealSnapshot{Action: "pay", AmountMinor: &charge}, r, dealTerms{Quantity: 2, PriceMinor: &price}, money, money, true, true, nil)
	assert.NotContains(t, line, "it comes to $120 · ")
	assert.Contains(t, line, "the offer says you pay $90")
}

// A payment on an offer whose rows owe less than its listed total is asked
// about with both figures; one that owes the listed total is not.
func TestAPaymentUnderTheListedTotalAsks(t *testing.T) {
	// 4000, the price of one of two, is refused when the offer is written.
	for _, owed := range []int64{5000, 8000} {
		approvedRetail(t)
		offer := strings.Replace(retailOffer(4000), `"price_minor": 4000`, `"quantity": 2, "price_minor": 4000`, 1)
		offer = strings.Replace(offer, `"amount_minor": 4000`, fmt.Sprintf(`"amount_minor": %d`, owed), 1)
		dealID := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
		dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input",
			writeJSON(t, `{"verbatim":"two lamps","max_total_minor":10000,"asked":{"item":"lamp","quantity":2}}`), "--opening", writeJSON(t, v1Opening))
		require.Equal(t, "GO", dealRun(t, "admit", "--deal", dealID, "--pack", retailPackPath(t))["verdict"])
		dealRun(t, "agree", offerOf(t, dealID), "--out", filepath.Join(t.TempDir(), "a.json"))
		input := fmt.Sprintf(`{"action":"pay","amount_minor":%d,"authorized_max_minor":%[1]d,"terms":{"item":"lamp","quantity":2,"price_minor":4000,"currency":"USD"},"who":%s,"recourse":{"rail":"card","refundable":true},"payment_ref_after_payment":true}`, owed, kettleWho)
		out, _ := invoke(t, "", "--profile", "deal", "deal", "check", "--deal", dealID, "--input", writeJSON(t, input), "--summary")
		if owed == 5000 {
			assert.Contains(t, out, "I said I'd check with you before paying")
			assert.Contains(t, out, "at the listed price it comes to $80 · the offer says you pay $50")
		} else {
			assert.NotContains(t, out, "the offer says you pay")
		}
	}
}

// Both figures over the limit are both said, and a seller is told nothing
// about what they pay.
func TestBothFiguresOverTheLimitAreSaidAndOnlyToTheBuyer(t *testing.T) {
	prop := &xdealv1.ProposeBody{}
	price := int64(6000)
	two := int64(2)
	prop.Terms.PriceMinor, prop.Terms.Quantity, prop.Terms.Currency = &price, &two, "USD"
	require.NoError(t, json.Unmarshal([]byte(`{"rows":[{"owed_by":"buyer","owed":{"amount_minor":11000,"currency":"USD"}}]}`), &prop.TermsRows))
	total, owed := listedOverLimit(prop, 10000)
	require.NotNil(t, owed)
	assert.Equal(t, []int64{12000, 11000}, []int64{*total, *owed})
	_, owed = listedOverLimit(prop, 12000)
	assert.Nil(t, owed)

	newV1Side(t)
	offer := strings.Replace(retailOffer(6000), `"price_minor": 6000`, `"quantity": 2, "price_minor": 6000`, 1)
	offer = strings.Replace(offer, `"amount_minor": 6000`, `"amount_minor": 10000`, 1)
	offer = strings.Replace(offer, `"role": "buyer"`, `"role": "seller"`, 1)
	dealID := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "offer.json"))["deal_id"].(string)
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input",
		writeJSON(t, `{"verbatim":"sell two lamps, at least 50 dollars","min_total_minor":5000}`), "--opening", writeJSON(t, v1Opening))
	agreed := dealRun(t, "agree", offerOf(t, dealID), "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "a.json"))
	assert.NotContains(t, fmt.Sprint(agreed["say"]), "you pay")
}

// The refusing rule is said: by its figure where the finding has one, by its
// id where it has no sentence, with a count of the others, and never a rule
// that only asks (actionstate#3897).
func TestADenialSaysWhichRule(t *testing.T) {
	w, _ := evidencecli.ActiveWording(evidencecli.Profile{})
	money := func(v int64) string { return spokenMoney(v, "USD") }
	none := func(dealRulesFinding) bool { return false }
	deny := func(id, check, more string) dealRulesFinding {
		f := dealRulesFinding{ID: id, Check: check, Verdict: "fail", Disposition: "deny", Reason: more}
		return f
	}
	caps := deny("r05#7d", "caps/5.1.0", "")
	caps.Limit = json.RawMessage(`50000`)
	ask := dealRulesFinding{ID: "a1", Check: "destination_rail/1", Verdict: "fail", Disposition: "ask"}
	for name, c := range map[string]struct {
		findings []dealRulesFinding
		floor    string
		want     string
	}{
		"a figure":            {[]dealRulesFinding{caps}, "", "it takes you over the $500 a week in your rules"},
		"a price per token":   {[]dealRulesFinding{deny("t", "rate_cap/1", "")}, "", "your rules cap the price per token, and this price is over it"},
		"the floor":           {[]dealRulesFinding{deny("f", "price_floor/1", "")}, "$5,000", "it's under the lowest price in your rules, $5,000"},
		"no figure":           {[]dealRulesFinding{deny("f", "price_floor/1", "")}, "", "it's under the lowest price in your rules"},
		"the way of paying":   {[]dealRulesFinding{deny("d", "destination_rail/1", "")}, "", "your rules don't allow paying by gift card"},
		"a rule of one's own": {[]dealRulesFinding{deny("x9#a", "mine/1", "secret pack text")}, "", "your rules don't allow this (rule x9)"},
		"two":                 {[]dealRulesFinding{deny("r", "dedupe/1", ""), caps, ask}, "", "your rules stop repeats, and this repeats one already recorded. One more of your rules also stops it"},
		"three":               {[]dealRulesFinding{deny("r", "dedupe/1", ""), caps, deny("s", "credential_pattern/1", "")}, "", "your rules stop repeats, and this repeats one already recorded. Two more of your rules also stop it"},
		"only asking":         {[]dealRulesFinding{ask, ask}, "", ""},
	} {
		r := &dealRules{Status: "evaluated", Verdict: "deny", Findings: c.findings}
		assert.Equal(t, c.want, denialSentence(w, r, "gift_card", c.floor, money, none), name)
	}
	own := &dealRules{Status: "evaluated", Verdict: "deny", Kind: "deal", Findings: []dealRulesFinding{caps}}
	assert.Empty(t, denialSentence(w, own, "", "", money, none))
}

// No refusal states a figure twice: the refusing rule's sentence states it,
// and the limit's own line is not said again, whoever set the limit.
func TestARefusalStatesAFigureOnce(t *testing.T) {
	w, _ := evidencecli.ActiveWording(evidencecli.Profile{})
	money := func(v int64) string { return spokenMoney(v, "USD") }
	none := func(dealRulesFinding) bool { return false }
	for check, key := range denialKeys {
		for _, mine := range []bool{true, false} {
			finding := dealRulesFinding{ID: "r05#per_purchase", Check: check + "/1", Verdict: "fail", Disposition: "deny", Limit: json.RawMessage(`2500`)}
			rules := &dealRules{Status: "evaluated", Verdict: "deny", Findings: []dealRulesFinding{finding}}
			result := dealCheckResult{Differences: []dealDifference{{Rule: "rules_deny", Field: "r05"}, {Rule: "limit_failed", Field: "r05"}}}
			facts := cardFacts{
				denial:       denialSentence(w, rules, "card", "$25", money, none),
				denialFigure: denialFigure(rules, "$25", money, none),
				brokenLimit:  []limitSaid{{"$25 per-order limit", mine}},
				limit:        limitSaid{"$25 per-order limit", mine},
				floor:        "$25",
			}
			why := strings.Join(cardWhy(w, result, dealSnapshot{Action: "pay"}, facts), ". ")
			assert.LessOrEqual(t, strings.Count(why, "$25"), 1, "%s %v: %s", key, mine, why)
		}
	}
	// The engine's reason tells whose limit it is.
	for reason, want := range map[string]string{
		"the amount is over the per-purchase limit you set": "it's over the $25 per purchase in your rules",
		"the amount is over the per-purchase limit":         "it's over $25 per purchase, the limit your rules started with. You can change it",
		"something else": "it's over the $25 per purchase in your rules",
	} {
		f := dealRulesFinding{ID: "r05#per_purchase", Check: "caps/1", Verdict: "fail", Disposition: "deny", Reason: reason, Limit: json.RawMessage(`2500`)}
		assert.Equal(t, want, denialSentence(w, &dealRules{Status: "evaluated", Verdict: "deny", Findings: []dealRulesFinding{f}}, "", "", money, none), reason)
	}
	assert.Equal(t, []limitSaid{{"$250 limit", true}}, figureSaid([]limitSaid{{"$25 per-order limit", true}, {"$250 limit", true}}, "$25"))
}
