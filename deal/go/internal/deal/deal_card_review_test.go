// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/action-state-group/capsule-evidence/capsulectl/cli"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Only a valid RFC 3339 stamp becomes a date (Go's parser also takes one-digit hours and a +24:00
// offset): the rest stays quoted as written.
func TestShopSaidDateAcceptsOnlyValidStamps(t *testing.T) {
	for _, in := range []string{"2027-01-05T3:30:00-08:00", "2027-01-05T23:30:00+24:00", "2027-01-05T23:30:00+23:60", "2027-01-05T23:30:00+5:30", "2027-01-05T25:30:00Z"} {
		assert.Equal(t, quotedShopText(in), shopSaidDate(in), in)
	}
	for in, want := range map[string]string{"2027-01-05T23:30:00+23:59": "Jan 5, 2027", "2027-01-05t23:30:00z": quotedShopText("2027-01-05t23:30:00z")} {
		assert.Equal(t, want, shopSaidDate(in), in)
	}
}

// goldenOfferCheck is the v1 pay check of the UCP offer with its conditions edited by set (an empty value
// deletes one) and the check input's own conditions, with extra check flags.
func offerCheckCard(t *testing.T, set map[string]string, payConds map[string]string, flags ...string) (string, map[string]any) {
	t.Helper()
	raw := readTestFile(t, "testdata/card-golden/ucp-offer.json")
	var offer map[string]any
	require.NoError(t, json.Unmarshal([]byte(strings.ReplaceAll(raw, "coffee.example", "kettle.example")), &offer))
	terms := offer["terms"].(map[string]any)
	cond := terms["conditions"].(map[string]any)
	for k, v := range set {
		if v == "" {
			delete(cond, k)
		} else {
			cond[k] = v
		}
	}
	b, err := json.Marshal(offer)
	require.NoError(t, err)
	id := noLayerAgreedWith(t, func(string) string { return string(b) })
	pay := map[string]any{"action": "pay", "amount_minor": 3024, "authorized_max_minor": 3024,
		"terms": map[string]any{"item": fmt.Sprint(terms["item"]), "price_minor": 3024, "currency": "USD"}, "payment_ref": strings.Repeat("ab", 32)}
	if len(payConds) > 0 {
		pay["terms"].(map[string]any)["conditions"] = payConds
	}
	pb, err := json.Marshal(pay)
	require.NoError(t, err)
	args := append([]string{"check", "--deal", id, "--input", writeJSON(t, string(pb))}, flags...)
	out := dealRun(t, args...)
	card, _ := out["card"].(string)
	return card, out
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	require.NoError(t, err)
	return string(b)
}

// (b) The shop's words and the date come from one source: a newer date in the check input drops the
// offer's older text for it.
func TestANewerCheckInputDateDropsTheOffersOlderShopText(t *testing.T) {
	card, out := offerCheckCard(t, map[string]string{"refund_policy_url": "", "delivery_date_shop_text": "ships by the end of December"},
		map[string]string{"delivery_by": "2027-01-09T12:00:00Z", "delivery_date_from": "shop"})
	require.NotEmpty(t, card, "%v", out)
	assert.NotContains(t, card, "end of December", "the older text is dropped")
	assert.Contains(t, card, "Jan 9, 2027 (UTC)")
}

// (c) With --picker-unknown the refund link is said once, with its off-site note and line break.
func TestAnUnknownPickerStillSaysTheRefundLinkOnceWithItsNote(t *testing.T) {
	card, out := offerCheckCard(t, map[string]string{"refund_policy_url": "https://elsewhere.example/refunds"}, nil, "--picker-unknown")
	require.NotEmpty(t, card, "%v", out)
	assert.Equal(t, 1, strings.Count(card, "https://elsewhere.example/refunds"), card)
	assert.Contains(t, card, "https://elsewhere.example/refunds\nThis link is not on kettle.example.", card)
}

// (e) A link that ends in a full stop is still followed by a line break, never by running text.
func TestALinkEndingInAFullStopIsFollowedByALineBreak(t *testing.T) {
	card, out := offerCheckCard(t, map[string]string{"refund_policy_url": "https://kettle.example/refunds."}, nil)
	require.NotEmpty(t, card, "%v", out)
	assert.Contains(t, card, "https://kettle.example/refunds.\n", card)
}

// (d) The "so I'm asking first" reason is said only when the check pauses: on a denied payment the
// card does not say it asks.
func TestAnAskingFirstReasonIsNotSaidOnADeny(t *testing.T) {
	finding := dealRulesFinding{ID: "r05-spending-limits#per_purchase", Check: "caps/5.1.0", Verdict: "fail", Reason: "the amount is over the per-purchase limit", Limit: json.RawMessage("2500"), Value: json.RawMessage("3200")}
	card, r := limitCards(t, true, false, finding)
	require.Equal(t, "pause", r.Verdict)
	assert.Contains(t, strings.Join(card.Why, "|"), "so I'm asking first")
	card, _ = limitCardsDenied(t, finding)
	assert.NotContains(t, strings.Join(card.Why, "|"), "asking first")
}

// limitCardsDenied is limitCards for a payment the rules deny.
func limitCardsDenied(t *testing.T, fs ...dealRulesFinding) (cli.Ask, dealCheckResult) {
	t.Helper()
	w := cli.BuiltinWording()
	cap, amount := int64(3500), int64(3200)
	state := dealState{who: dealWho{Name: "Harbor Cases", Domain: "harborcases.example"}, intent: dealIntent{Verbatim: "buy it", MaxTotalMinor: &cap},
		terms: dealTerms{Currency: "USD"}}
	snap := dealSnapshot{Action: "pay", AmountMinor: &amount}
	r := dealCheckResult{Verdict: "deny", Differences: diffs("rules_deny"),
		Recipient: &dealRecipient{Name: "Harbor Cases", FirstTime: true},
		Options:   []dealOption{{ID: "ok"}},
		Rules:     &dealRules{Status: "evaluated", Verdict: "deny", Findings: fs}}
	labelOptions(w, &r, snap, state)
	return checkCard(w, state, snap, r, nil), r
}

// A delivery date added from the offer (the check input names none) keeps the offer's source and words
// beside it: the shop's date is not said as one the agent set.
func TestAnOffersDateKeepsItsSourceAndWordsWhenTheCheckNamesNone(t *testing.T) {
	card, out := offerCheckCard(t, map[string]string{"refund_policy_url": "", "delivery_date_shop_text": "by Friday"}, nil)
	require.NotEmpty(t, card, "%v", out)
	assert.Contains(t, card, "I noted that the shop said it would arrive by \"\u2068by Friday\u2069\"")
	assert.NotContains(t, card, "I found no delivery date from the shop")
}

// With --picker-unknown a refund link the check input itself carries is said once, with its off-site note.
func TestAnUnknownPickerWithTheLinkInTheCheckInputSaysItOnce(t *testing.T) {
	card, out := offerCheckCard(t, map[string]string{"refund_policy_url": "https://elsewhere.example/refunds"},
		map[string]string{"refund_policy_url": "https://elsewhere.example/refunds"}, "--picker-unknown")
	require.NotEmpty(t, card, "%v", out)
	assert.Equal(t, 1, strings.Count(card, "https://elsewhere.example/refunds"), card)
	assert.Contains(t, card, "https://elsewhere.example/refunds\nThis link is not on kettle.example.", card)
}

// withOfferValues adds the offer's date together with its source and words when the picks carry none of
// them (the date it added is not one the check named).
func TestWithOfferValuesAddsAnOffersDateWithItsSourceAndWords(t *testing.T) {
	state := dealState{offerConditions: map[string]string{"delivery_by": "2027-01-06T07:30:00Z", "delivery_date_from": "shop", "delivery_date_shop_text": "by Friday"}}
	var fields []string
	for _, a := range withOfferValues(nil, state) {
		fields = append(fields, a.Field)
	}
	assert.ElementsMatch(t, []string{fieldDeliveryBy, fieldDeliveryDateFrom, fieldDeliveryShopText}, fields)
}
