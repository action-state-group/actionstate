// SPDX-License-Identifier: Apache-2.0

package deal

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	toldAddress     = "14 Made Up Street, Springfield"
	placeOrder      = `{"action":"commit","who":{"name":"Kettle Shop","domain":"kettle.example"},"terms":{"item":"lamp","price_minor":6000,"currency":"USD","place":"` + toldAddress + `"},"amount_minor":6000,"recourse":{"rail":"card","refundable":true}}`
	shareTheAddress = `{"action":"share_contact","disclosing_to":"counterparty","description":"where to deliver","disclosing":["address"]}`
)

var placePay = strings.Replace(placeOrder, `"commit",`, `"pay","payment_ref":"INV-A1","authorized_max_minor":6000,`, 1)

// addressDeal is a deal whose agreed offer names the buyer's address as the
// place, up to the first order check and the approval to give the address;
// told notes the address as given to the seller.
func addressDeal(t *testing.T, told bool) string {
	t.Helper()
	newV1Side(t)
	offer := strings.Replace(v1OfferInput, `"currency": "USD"},`, `"currency": "USD", "place": "`+toldAddress+`"},`, 1)
	offered := dealRun(t, "offer", "--input", writeJSON(t, offer), "--out", filepath.Join(t.TempDir(), "o.json"))
	id := offered["deal_id"].(string)
	intent := dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp"}`), "--opening", writeJSON(t, v1Opening))
	dealRun(t, "agree", offered["offer"].(string), "--admit", sealAdmit(t, "GO"), "--intent", intent["intent"].(string), "--out", filepath.Join(t.TempDir(), "a.json"))
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, v1BuyerIntent))
	approveCheck(t, id, dealCheckOf(t, id, placeOrder))
	approveCheck(t, id, dealCheckOf(t, id, shareTheAddress))
	if told {
		dealRun(t, "note", "--deal", id, "--kind", "disclosure", "--input", writeJSON(t, `{"fields":[{"class":"address","value":"`+toldAddress+`"}]}`))
	}
	return id
}

func approveCheck(t *testing.T, id string, check map[string]interface{}) {
	t.Helper()
	if card, _ := check["card"].(string); card != "" {
		dealRun(t, "note", "--deal", id, "--kind", "approval", "--check", check["check_id"].(string), "--choice", "proceed", "--said", "ok", "--shown-card", shownCard(t, card))
	}
}

// Once the address was noted as given to the seller, every check naming it as
// the place ends as it does without that note, through to the payment
// (actionstate#4288).
func TestAnAddressGivenToTheSellerStaysThePlaceOfLaterChecks(t *testing.T) {
	verdicts := map[bool][]string{}
	for _, told := range []bool{false, true} {
		id := addressDeal(t, told)
		for _, in := range []string{
			placeOrder,
			placePay,
			`{"action":"cancel","terms":{"place":"` + strings.ToUpper(toldAddress) + `"}}`,
			`{"action":"share_contact","disclosing_to":"counterparty","disclosing":["phone"],"terms":{"place":"` + toldAddress + `"}}`,
		} {
			check := dealCheckOf(t, id, in)
			verdicts[told] = append(verdicts[told], check["verdict"].(string))
			approveCheck(t, id, check)
		}
	}
	assert.Equal(t, verdicts[false], verdicts[true])
}

// Only the place is read past: the address anywhere else in the same check,
// and any other private value in the place, still refuse it, and the refusal
// names the member.
func TestAToldAddressElsewhereStillRefusesTheCheck(t *testing.T) {
	id := addressDeal(t, true)
	const refusal = "text kept only on this device. It is in terms."
	inNote := strings.Replace(placePay, `"terms":{`, `"terms":{"conditions":{"gate_note":"bring it to `+toldAddress+`"},`, 1)
	assert.Contains(t, v1Err(t, "check", "--deal", id, "--input", writeJSON(t, inNote)), refusal+"conditions.gate_note:")
	inItem := strings.Replace(placePay, `"item":"lamp"`, `"item":"lamp for `+toldAddress+`"`, 1)
	assert.Contains(t, v1Err(t, "check", "--deal", id, "--input", writeJSON(t, inItem)), refusal+"item:")
	inPlace := strings.Replace(placePay, `"place":"`+toldAddress, `"place":"kettle.example, `+toldAddress, 1)
	err := v1Err(t, "check", "--deal", id, "--input", writeJSON(t, inPlace))
	assert.Contains(t, err, refusal+"place:")
	assert.NotContains(t, err, toldAddress)
	inName := strings.Replace(placePay, `"terms":{`, `"terms":{"conditions":{"springfield_gate":"yes"},`, 1)
	approveCheck(t, id, dealCheckOf(t, id, strings.Replace(shareTheAddress, `["address"]`, `["name","other_contact","pickup_area"]`, 1)))
	dealRun(t, "note", "--deal", id, "--kind", "disclosure", "--input", writeJSON(t, `{"fields":[{"class":"name","value":"Bo"},{"class":"pickup_area","value":"Springfield"},{"class":"pickup_area","value":"Madison"},{"class":"other_contact","value":"Madison"}]}`))
	err = v1Err(t, "check", "--deal", id, "--input", writeJSON(t, inName))
	assert.Contains(t, err, "It is in the name of a member of terms.conditions:")
	assert.NotContains(t, err, "springfield")
	withCode := strings.Replace(placePay, `"terms":{`, `"terms":{"conditions":{"pin_4821":"`+toldAddress+`"},`, 1)
	assert.NotContains(t, v1Err(t, "check", "--deal", id, "--input", writeJSON(t, withCode)), "4821")
	// A name of two letters refuses the place it is in, and no other: it is in
	// the member name "body" too.
	shortName := strings.Replace(placePay, `"place":"`, `"place":"Bo, `, 1)
	assert.Contains(t, v1Err(t, "check", "--deal", id, "--input", writeJSON(t, shortName)), refusal+"place:")
	approveCheck(t, id, dealCheckOf(t, id, strings.Replace(shareTheAddress, `["address"]`, `["name"]`, 1)))
	dealRun(t, "note", "--deal", id, "--kind", "disclosure", "--input", writeJSON(t, `{"fields":[{"class":"name","value":"Ade"}]}`))
	dealCheckOf(t, id, placePay) // "Made Up Street" only has its letters
	// Two letters of three bytes each are a short name too.
	approveCheck(t, id, dealCheckOf(t, id, strings.Replace(shareTheAddress, `["address"]`, `["address","name"]`, 1)))
	dealRun(t, "note", "--deal", id, "--kind", "disclosure", "--input", writeJSON(t, `{"fields":[{"class":"address","value":"\u5c71\u7530\u753a 14"},{"class":"name","value":"\u5c71\u7530"}]}`))
	dealCheckOf(t, id, strings.Replace(placePay, toldAddress, "\u5c71\u7530\u753a 14", 1))
	assert.Contains(t, v1Err(t, "check", "--deal", id, "--input", writeJSON(t, strings.Replace(placePay, toldAddress, "\u5c71\u7530, \u5c71\u7530\u753a 14", 1))), refusal+"place:")
	sameWord := strings.Replace(placePay, `"place":"`+toldAddress, `"place":"Madison`, 1)
	assert.Contains(t, v1Err(t, "check", "--deal", id, "--input", writeJSON(t, sameWord)), refusal+"place:", "also a contact detail")
	dealCheckOf(t, id, placePay)
}

// An address noted only for somebody else, such as a courier, is not one the
// seller was given; once the seller has it too, it is.
func TestAnAddressGivenToSomebodyElseIsNotReadPast(t *testing.T) {
	id := addressDeal(t, false)
	courier := `{"to":"other","who":{"name":"Courier","domain":"courier.example"},"fields":[{"class":"address","value":"` + toldAddress + `"}]}`
	approveCheck(t, id, dealCheckOf(t, id, `{"action":"share_contact","disclosing_to":"other","recipient":{"name":"Courier","domain":"courier.example"},"disclosing":["address"]}`))
	dealRun(t, "note", "--deal", id, "--kind", "disclosure", "--input", writeJSON(t, courier))
	assert.Contains(t, v1Err(t, "check", "--deal", id, "--input", writeJSON(t, placePay)), "It is in terms.place:")
	approveCheck(t, id, dealCheckOf(t, id, shareTheAddress))
	dealRun(t, "note", "--deal", id, "--kind", "disclosure", "--input", writeJSON(t, `{"fields":[{"class":"address","value":"`+toldAddress+`"}]}`))
	dealCheckOf(t, id, placePay)
}

// A copy to share made after such a check is written or refused as it was
// before the check, and never carries the address where it did not.
func TestACopyAfterACheckWithAToldAddress(t *testing.T) {
	usePluginVerify(t)
	id := addressDeal(t, true)
	copies := func() map[string]string {
		out := map[string]string{}
		for _, audience := range []string{"counterparty", "audit", "adjudicator"} {
			path := filepath.Join(t.TempDir(), audience+".json")
			_, err := invoke(t, "", shareArgs(id, audience, path)...)
			if err != nil {
				out[audience] = err.Error()
				assert.NoFileExists(t, path)
				continue
			}
			out[audience] = strings.Repeat("address ", strings.Count(string(mustRead(t, path)), toldAddress))
		}
		return out
	}
	before := copies()
	approveCheck(t, id, dealCheckOf(t, id, placePay))
	assert.Equal(t, before, copies())
}

// One refusal names every member a check input lacks (actionstate#4289).
func TestACheckNamesEveryMissingMemberAtOnce(t *testing.T) {
	newV1Side(t)
	offered := dealRun(t, "offer", "--input", writeJSON(t, v1OfferInput), "--out", filepath.Join(t.TempDir(), "o.json"))
	id := offered["deal_id"].(string)
	dealRun(t, "note", "--deal", id, "--kind", "intent", "--input", writeJSON(t, `{"verbatim":"buy the lamp"}`), "--opening", writeJSON(t, `{"type":"purchase","who":{"name":"Kettle Shop","domain":"kettle.example"}}`))
	for in, want := range map[string][]string{
		`{"action":"pay","amount_minor":6000}`:                                                 {`"recourse"`, `"payment_ref"`, `"authorized_max_minor"`},
		`{"action":"pay","amount_minor":6000,"recourse":{"rail":"invoice","refundable":true}}`: {`"payment_ref"`, `"authorized_max_minor"`},
		`{"action":"share_contact"}`:                                                           {`"disclosing"`, `"disclosing_to"`},
		`{"action":"share_contact","disclosing_to":"platform"}`:                                {`"disclosing"`, `"recipient"`},
	} {
		err := v1Err(t, "check", "--deal", id, "--input", writeJSON(t, in))
		for _, member := range want {
			assert.Contains(t, err, member, in)
		}
	}
	err := v1Err(t, "check", "--deal", id, "--input", writeJSON(t, `{"action":"pay","amount_minor":6000,"recourse":{"rail":"lightning","refundable":false}}`))
	require.Contains(t, err, "records payment_ref")
	assert.NotContains(t, err, "authorized_max_minor")
}

// With an account agreed, a payment by invoice that states none lacks it too.
func TestAMissingAccountIsNamedWithTheOthers(t *testing.T) {
	agreed := dealState{agreed: dealTerms{Conditions: map[string]string{bankAccountCondition: "GB29NWBK60161331926819"}}}
	snap := dealSnapshot{Action: "pay", Recourse: &dealRecourse{Rail: "invoice"}}
	assert.Len(t, missingFromCheck(snap, agreed, true), 3)
	snap.Terms = &dealTerms{Conditions: map[string]string{bankAccountCondition: ""}}
	assert.Len(t, missingFromCheck(snap, agreed, true), 2, "none named by the invoice is stated")
}

// The shop's own article number stays readable past a told address too
// (actionstate#4389), and digits that are not the shop's stay refused.
func TestAToldAddressKeepsTheShopsOwnNumber(t *testing.T) {
	const sku = "48213375"
	_, id := skuDeal(t, newTestShop(t), sku, sku)
	approveCheck(t, id, dealCheckOf(t, id, shareTheAddress))
	dealRun(t, "note", "--deal", id, "--kind", "disclosure", "--input", writeJSON(t, `{"fields":[{"class":"address","value":"`+toldAddress+`"}]}`))
	pay := strings.Replace(strings.Replace(shopPay, "LAMP-1", sku, 1), `"terms":{`, `"terms":{"place":"`+toldAddress+`",`, 1)
	require.Contains(t, pay, toldAddress)
	other := strings.Replace(pay, `"shop_sku"`, `"call_us_at": "`+sku+`", "shop_sku"`, 1)
	assert.ErrorContains(t, dealRunErr(t, "check", "--deal", id, "--input", writeJSON(t, other)), "raw phone number in terms.conditions.call_us_at")
	assert.NoError(t, dealRunErr(t, "check", "--deal", id, "--input", writeJSON(t, pay)))
}

// Refund terms that are too long are refused as that, not as private text.
func TestRefundTermsTooLongAreRefusedAsThat(t *testing.T) {
	id := addressDeal(t, true)
	long := strings.Replace(placePay, `"terms":{`, `"terms":{"conditions":{"refund_terms":"`+strings.Repeat("a ", 1001)+`"},`, 1)
	err := v1Err(t, "check", "--deal", id, "--input", writeJSON(t, long))
	assert.Contains(t, err, "terms.conditions.refund_terms is longer than 2000 characters")
	assert.NotContains(t, err, "kept only on this device")
}
