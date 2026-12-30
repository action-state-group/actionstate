package deal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/action-state-group/actionstate/deal/go/dealprofile/xdealv1"
)

// counterInput is an offer of role's side to key at price, nil for none, with
// counter_to when answers is not empty.
func counterInput(t *testing.T, role, key string, price any, answers string) string {
	t.Helper()
	var offer map[string]any
	require.NoError(t, json.Unmarshal([]byte(offerTo(key)), &offer))
	offer["role"] = role
	terms := offer["terms"].(map[string]any)
	delete(terms, "deposit_minor")
	terms["price_minor"] = price
	if price == nil {
		delete(terms, "price_minor")
	}
	for _, r := range offer["terms_rows"].(map[string]any)["rows"].([]any) {
		if owed, ok := r.(map[string]any)["owed"].(map[string]any); ok && owed["amount_minor"] != nil {
			if price == nil {
				delete(owed, "amount_minor")
				delete(owed, "currency")
			} else {
				owed["amount_minor"] = price
			}
		}
	}
	if answers != "" {
		offer["counter_to"] = xdealv1.RefTo(answers)
	}
	b, err := json.Marshal(offer)
	require.NoError(t, err)
	return writeJSON(t, string(b))
}

type limitDeal struct{ offer, id, file string }

// refusedSays runs a `deal offer` that must be refused and returns the
// sentence for the person.
func refusedSays(t *testing.T, input, counterTo string) string {
	t.Helper()
	out, err := invoke(t, "", "--profile", "deal", "deal", "offer", "--input", input, "--counter-to", counterTo, "--out", filepath.Join(t.TempDir(), "offer.json"))
	require.Error(t, err)
	var said struct{ Say, Reason string }
	require.NoError(t, json.NewDecoder(strings.NewReader(out)).Decode(&said), out)
	return said.Reason
}

// sendOffer runs `deal offer` in the profile that is active.
func sendOffer(t *testing.T, input string, more ...string) limitDeal {
	t.Helper()
	file := filepath.Join(t.TempDir(), "offer.json")
	sent := dealRun(t, append([]string{"offer", "--input", input, "--out", file}, more...)...)
	return limitDeal{offer: sent["offer"].(string), id: sent["deal_id"].(string), file: file}
}

// refusedOffer runs a `deal offer` that must be refused and leave no file.
func refusedOffer(t *testing.T, input string, more ...string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "offer.json")
	msg := v1Err(t, append([]string{"offer", "--input", input, "--out", file}, more...)...)
	_, err := os.Stat(file)
	assert.ErrorIs(t, err, os.ErrNotExist)
	return msg
}

func openNote(t *testing.T, dealID, input string) {
	t.Helper()
	dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--opening", writeJSON(t, v1Opening), "--input", writeJSON(t, input))
}

func laterNote(t *testing.T, dealID, input string) map[string]any {
	t.Helper()
	return dealRun(t, "note", "--deal", dealID, "--kind", "intent", "--input", writeJSON(t, input))
}

func confirmedNote(t *testing.T, dealID, input string) {
	t.Helper()
	asked := laterNote(t, dealID, input)
	dealRun(t, "note", "--deal", dealID, "--kind", "approval", "--check", asked["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes")
}

// A counter-offer, and the deals that follow it by counter-offer, are held to
// the person's own limit (actionstate#4285).
func TestACounterOfferIsHeldToThePersonsLimit(t *testing.T) {
	requireNotedRequest = true
	t.Cleanup(func() { requireNotedRequest = false })
	// The person's side receives the other side's offer of 60.00.
	received := func(t *testing.T, theirs string) (me, them v1Side, got limitDeal) {
		me, them = newV1Side(t), newV1Side(t)
		got = sendOffer(t, counterInput(t, theirs, me.party.signer, 6000, ""))
		me.act(t)
		dealRun(t, "receive", got.file)
		return me, them, got
	}

	t.Run("a seller's lowest price", func(t *testing.T) {
		_, them, got := received(t, "buyer")
		openNote(t, got.id, `{"verbatim":"sell it, at least 70","party_role":"seller","min_total_minor":7000}`)
		counter := func(price any) string { return counterInput(t, "seller", them.party.signer, price, "") }
		msg := refusedOffer(t, counter(6000), "--counter-to", got.offer)
		assert.Contains(t, msg, "the offer is $60.00, below the lowest price you will take, $70.00")
		assert.Contains(t, msg, "deal note --deal "+got.id+" ")
		assert.Contains(t, refusedOffer(t, counter(nil), "--counter-to", got.offer), "the offer states no total")
		assert.Equal(t, "I haven't sent it: this offer is $60, below the least you will take, $70. If you'll take less, tell me the least you will take now.", refusedSays(t, counter(6000), got.offer))
		assert.Equal(t, "I haven't sent it: this offer states no total price, so I can't check it against your limit of $70. Tell me the total to offer, or 0 if it is free.", refusedSays(t, counter(nil), got.offer))
		assert.Equal(t, "I haven't sent it: your limit is $70 and this offer is €80, in another currency, so I can't compare them. Tell me your limit in the offer's currency, or a price in your limit's currency.", refusedSays(t, inCurrency(t, counter(8000), "EUR"), got.offer))
		assert.Contains(t, refusedOffer(t, counterInput(t, "seller", them.party.signer, 6000, got.offer)),
			"below the lowest price", "counter_to in the input file")

		first := sendOffer(t, counter(8000), "--counter-to", got.offer)
		openNote(t, first.id, `{"verbatim":"sell it","party_role":"seller"}`)
		msg = refusedOffer(t, counter(6500), "--counter-to", first.offer)
		assert.Contains(t, msg, "below the lowest price you will take, $70.00", "two deals back")
		assert.Contains(t, msg, "deal note --deal "+got.id+" ")
		laterNote(t, first.id, `{"verbatim":"60 is fine","min_total_minor":6000}`)
		assert.Contains(t, refusedOffer(t, counter(6500), "--counter-to", first.offer), "$70.00", "no yes")

		// A floor raised later holds the counter already sent.
		laterNote(t, got.id, `{"verbatim":"at least 90","min_total_minor":9000}`)
		out := filepath.Join(t.TempDir(), "agreement.json")
		assert.Contains(t, v1Err(t, "agree", first.offer, "--admit", sealAdmit(t, "GO"), "--out", out),
			"the offer is $80.00, below the lowest price you will take, $90.00")

		confirmedNote(t, got.id, `{"verbatim":"65 is fine","min_total_minor":6500}`)
		sendOffer(t, counter(6500), "--counter-to", got.offer)
	})

	t.Run("a buyer's maximum", func(t *testing.T) {
		_, them, got := received(t, "seller")
		openNote(t, got.id, `{"verbatim":"a lamp, at most 50","party_role":"buyer","max_total_minor":5000}`)
		counter := counterInput(t, "buyer", them.party.signer, 6000, "")
		assert.Contains(t, refusedOffer(t, counter, "--counter-to", got.offer), "the offer is $60.00, over the most you will pay, $50.00")
		assert.Equal(t, "I haven't sent it: this offer is $60, over the most you will pay, $50. If you'll pay more, tell me the most you will pay now.", refusedSays(t, counter, got.offer))
		confirmedNote(t, got.id, `{"verbatim":"up to 60","max_total_minor":6000}`)
		sendOffer(t, counter, "--counter-to", got.offer)
	})

	t.Run("a seller's lowest price moved to another currency", func(t *testing.T) {
		_, them, got := received(t, "buyer")
		openNote(t, got.id, `{"verbatim":"at least 70","party_role":"seller","min_total_minor":7000}`)
		first := sendOffer(t, counterInput(t, "seller", them.party.signer, 8000, ""), "--counter-to", got.offer)
		openNote(t, first.id, `{"verbatim":"at least 70","party_role":"seller","min_total_minor":7000}`)
		euros := inCurrency(t, counterInput(t, "seller", them.party.signer, 8000, ""), "EUR")
		assert.Contains(t, refusedOffer(t, euros, "--counter-to", first.offer), "the offer is in EUR")
		// A floor is sealed as a commitment, so the same figure can be confirmed.
		confirmedNote(t, first.id, `{"verbatim":"70 euros","min_total_minor":7000,"asked":{"currency":"EUR"}}`)
		sendOffer(t, euros, "--counter-to", first.offer)
	})

	t.Run("a listed price over the limit, and two currencies", func(t *testing.T) {
		_, them, got := received(t, "seller")
		openNote(t, got.id, `{"verbatim":"at most 100","party_role":"buyer","max_total_minor":10000}`)
		offer := func(rows, currency string) string {
			raw, err := os.ReadFile(counterInput(t, "buyer", them.party.signer, 12000, ""))
			require.NoError(t, err)
			return writeJSON(t, strings.Replace(string(raw), `"amount_minor":12000,"currency":"USD"`, `"amount_minor":`+rows+`,"currency":"`+currency+`"`, 1))
		}
		assert.Equal(t, "I haven't sent it: at the listed price the order comes to $120, over your $100 limit, but this offer says you pay $90. If $90 is the price, tell me to list it at that. If you'll pay up to $120, tell me the most you will pay now.", refusedSays(t, offer("9000", "USD"), got.offer))
		assert.Equal(t, "I haven't sent it: this offer states amounts in two currencies, so I can't hold it to your limit of $100. Tell me the price in one currency.", refusedSays(t, offer("9000", "EUR"), got.offer))
	})

	t.Run("no limit noted", func(t *testing.T) {
		_, them, got := received(t, "buyer")
		sendOffer(t, counterInput(t, "seller", them.party.signer, 100, ""), "--counter-to", got.offer)
	})

	t.Run("a counter received", func(t *testing.T) {
		buyer, seller := newV1Side(t), newV1Side(t)
		buyer.act(t)
		mine := sendOffer(t, counterInput(t, "buyer", seller.party.signer, 6000, ""))
		openNote(t, mine.id, `{"verbatim":"a lamp, at most 60","party_role":"buyer","max_total_minor":6000}`)
		seller.act(t)
		dealRun(t, "receive", mine.file)
		theirs := sendOffer(t, counterInput(t, "seller", buyer.party.signer, 8000, ""), "--counter-to", mine.offer)
		buyer.act(t)
		dealRun(t, "receive", theirs.file)
		agree := func() []string {
			return []string{"agree", theirs.offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "agreement.json")}
		}
		openNote(t, theirs.id, `{"verbatim":"a lamp","party_role":"buyer"}`)
		msg := v1Err(t, agree()...)
		assert.Contains(t, msg, "the offer is $80.00, over the most you will pay, $60.00")
		assert.Contains(t, msg, "deal note --deal "+mine.id+" ")
		laterNote(t, theirs.id, `{"verbatim":"up to 80","max_total_minor":8000}`)
		assert.Contains(t, v1Err(t, agree()...), "$60.00", "no yes")
		confirmedNote(t, mine.id, `{"verbatim":"up to 80","max_total_minor":8000}`)
		dealRun(t, agree()...)
	})
}

// A sealed limit set holds no currency, and two currencies cannot be
// compared: read from the journal, through the command.
func TestALimitInAnotherCurrency(t *testing.T) {
	requireNotedRequest = true
	t.Cleanup(func() { requireNotedRequest = false })
	// The buyer offers 60.00 under a limit of 100.00 USD; the seller counters
	// at 80.00, and the buyer opens the counter's deal with first.
	countered := func(t *testing.T, price any, currency, first string) (seller v1Side, mine, theirs limitDeal) {
		buyer, seller := newV1Side(t), newV1Side(t)
		buyer.act(t)
		mine = sendOffer(t, counterInput(t, "buyer", seller.party.signer, 6000, ""))
		openNote(t, mine.id, `{"verbatim":"at most 100 dollars","party_role":"buyer","max_total_minor":10000}`)
		seller.act(t)
		dealRun(t, "receive", mine.file)
		theirs = sendOffer(t, inCurrency(t, counterInput(t, "seller", buyer.party.signer, price, ""), currency), "--counter-to", mine.offer)
		buyer.act(t)
		dealRun(t, "receive", theirs.file)
		openNote(t, theirs.id, first)
		return seller, mine, theirs
	}
	agree := func(t *testing.T, offer string) []string {
		return []string{"agree", offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "agreement.json")}
	}
	inEuros := `{"verbatim":"at most 90 euros","party_role":"buyer","max_total_minor":9000,"asked":{"currency":"EUR"}}`

	t.Run("both hold", func(t *testing.T) {
		seller, _, theirs := countered(t, 8000, "USD", inEuros)
		assert.Contains(t, v1Err(t, agree(t, theirs.offer)...), "the offer is in USD and the most you will pay is in EUR")
		counter := inCurrency(t, counterInput(t, "buyer", seller.party.signer, 4000, ""), "EUR")
		assert.Contains(t, refusedOffer(t, counter, "--counter-to", theirs.offer), "the offer is in EUR and the most you will pay is in USD")
	})

	t.Run("an offer that names no currency", func(t *testing.T) {
		seller, _, theirs := countered(t, 8000, "", inEuros)
		assert.Contains(t, v1Err(t, agree(t, theirs.offer)...), "the offer names no currency")
		counter := inCurrency(t, counterInput(t, "buyer", seller.party.signer, 4000, ""), "")
		assert.Contains(t, refusedOffer(t, counter, "--counter-to", theirs.offer), "the offer names no currency")
	})

	t.Run("a confirmed change of currency", func(t *testing.T) {
		seller, _, theirs := countered(t, 8000, "USD", `{"verbatim":"at most 90 dollars","party_role":"buyer","max_total_minor":9000}`)
		counter := inCurrency(t, counterInput(t, "buyer", seller.party.signer, 4000, ""), "EUR")
		assert.Contains(t, refusedOffer(t, counter, "--counter-to", theirs.offer), "the offer is in EUR")
		// The same figure in another currency is no change the journal lets
		// the person confirm.
		same := laterNote(t, theirs.id, `{"verbatim":"90 euros","max_total_minor":9000,"asked":{"currency":"EUR"}}`)
		assert.Contains(t, v1Err(t, "note", "--deal", theirs.id, "--kind", "approval", "--check", same["capsule_id"].(string), "--choice", "confirm_limits", "--said", "yes"), "nothing to confirm")
		confirmedNote(t, theirs.id, `{"verbatim":"95 euros","max_total_minor":9500,"asked":{"currency":"EUR"}}`)
		sendOffer(t, counter, "--counter-to", theirs.offer)
	})
}

// inCurrency is the offer input at path with currency, none when empty.
func inCurrency(t *testing.T, path, currency string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	if currency == "" {
		return writeJSON(t, strings.NewReplacer(`"currency":"USD",`, "", `,"currency":"USD"`, "").Replace(string(raw)))
	}
	return writeJSON(t, strings.ReplaceAll(string(raw), `"USD"`, `"`+currency+`"`))
}

// A yes to another action carries the figure over and lifts nothing behind it.
func TestAYesToAnActionKeepsTheLimitBehind(t *testing.T) {
	requireNotedRequest = true
	t.Cleanup(func() { requireNotedRequest = false })
	buyer, seller := newV1Side(t), newV1Side(t)
	buyer.act(t)
	mine := sendOffer(t, counterInput(t, "buyer", seller.party.signer, 6000, ""))
	openNote(t, mine.id, `{"verbatim":"at most 60","party_role":"buyer","max_total_minor":6000}`)
	seller.act(t)
	dealRun(t, "receive", mine.file)
	theirs := sendOffer(t, counterInput(t, "seller", buyer.party.signer, 8000, ""), "--counter-to", mine.offer)
	buyer.act(t)
	dealRun(t, "receive", theirs.file)
	openNote(t, theirs.id, `{"verbatim":"a lamp, up to 80","party_role":"buyer","max_total_minor":8000,"allowed":["pay"]}`)
	confirmedNote(t, theirs.id, `{"verbatim":"you may cancel too","max_total_minor":8000,"allowed":["pay","cancel"]}`)
	assert.Contains(t, v1Err(t, "agree", theirs.offer, "--admit", sealAdmit(t, "GO"), "--out", filepath.Join(t.TempDir(), "agreement.json")),
		"over the most you will pay, $60.00")
}

func TestWhichLimitHolds(t *testing.T) {
	lim := func(amount int64, currency, id string) heldLimit {
		return heldLimit{amount: &amount, currency: currency, dealID: id}
	}
	ids := func(held []heldLimit) (out []string) {
		for _, h := range held {
			out = append(out, h.dealID)
		}
		return out
	}
	for _, c := range []struct {
		name   string
		own    []heldLimit
		behind heldLimit
		role   string
		want   []string
	}{
		{"nothing here", nil, lim(5, "USD", "behind"), "buyer", []string{"behind"}},
		{"a buyer's lower", []heldLimit{lim(9, "USD", "own")}, lim(5, "USD", "behind"), "buyer", []string{"behind"}},
		{"a buyer's own lower", []heldLimit{lim(4, "USD", "own")}, lim(5, "USD", "behind"), "buyer", []string{"own"}},
		{"a seller's higher", []heldLimit{lim(4, "USD", "own")}, lim(5, "USD", "behind"), "seller", []string{"behind"}},
		{"another currency", []heldLimit{lim(1, "EUR", "own")}, lim(5, "USD", "behind"), "buyer", []string{"own", "behind"}},
		{"no currency here takes the one behind", []heldLimit{lim(4, "", "own")}, lim(5, "USD", "behind"), "buyer", []string{"own"}},
	} {
		got := addLimit(c.own, c.behind, c.role)
		assert.Equal(t, c.want, ids(got), c.name)
		assert.Contains(t, []string{"USD", "EUR"}, got[0].currency, c.name)
	}
}
